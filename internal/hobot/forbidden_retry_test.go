package hobot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestForbiddenAlternateRoutes(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		limit, want  int
	}{
		{"automatic", "", 2, 3},
		{"override", `,"forbidden_retries":4`, 2, 5},
		{"override zero", `,"forbidden_retries":0`, 2, 1},
		{"override server zero", `,"forbidden_retries":4`, 0, 5},
		{"null", `,"forbidden_retries":null`, 1, 2},
		{"override pinned", `,"forbidden_retries":4,"proxy":"a"`, 2, 1},
		{"override pool", `,"forbidden_retries":4,"proxy":"group"`, 2, 2},
		{"override retry false", `,"forbidden_retries":4,"retry":false`, 2, 1},
		{"override policy", `,"forbidden_retries":4,"retry_policy":{"attempts":3,"backoff_ms":1}`, 2, 1}, {"base64", `,"body_encoding":"base64"`, 2, 3}, {"one retry", "", 1, 2}, {"disabled", "", 0, 1},
		{"pinned", `,"proxy":"a"`, 2, 1}, {"pool", `,"proxy":"group"`, 2, 2},
		{"retry false", `,"retry":false`, 2, 1},
		{"policy", `,"retry_policy":{"attempts":3,"backoff_ms":1}`, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			endpoints := map[string]string{}
			for _, name := range []string{"a", "b", "c", "d", "e"} {
				proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					w.Header().Set("X-Fixture", "refused")
					w.WriteHeader(403)
					_, _ = w.Write([]byte("refused"))
				}))
				t.Cleanup(proxy.Close)
				endpoints[name] = proxy.URL
			}
			endpoints["alias"] = endpoints["a"]
			h := rotationHandler(t, proxyConfig{Proxies: endpoints, Pools: map[string][]string{"group": {"a", "b"}}, forbiddenRetries: &tc.limit})
			got := decodeResult(t, postOperation(t, h, fmt.Sprintf(`{"request":{"url":"http://fixture.invalid/page"}%s}`, tc.fields)))
			if got.Status != 403 || discoveryBody(got) != "refused" || calls.Load() != int32(tc.want) {
				t.Fatalf("result=%+v calls=%d want=%d", got, calls.Load(), tc.want)
			}
		})
	}
}

func TestForbiddenExclusions(t *testing.T) {
	for _, tc := range []struct{ name, request, headers string }{
		{"post", `"method":"POST",`, ""}, {"body", `"body":"pear",`, ""},
		{"challenge", "", "Cf-Mitigated"}, {"server pause", "", "Retry-After"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tc.headers != "" {
					w.Header()[tc.headers] = []string{""}
				}
				w.WriteHeader(403)
			}))
			t.Cleanup(proxy.Close)
			h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": proxy.URL, "b": rotationEndpoint(t, "unexpected")}})
			got := decodeResult(t, postOperation(t, h, fmt.Sprintf(`{"request":{%s"url":"http://fixture.invalid/page"}}`, tc.request)))
			if got.Status != 403 || calls.Load() != 1 {
				t.Fatalf("result=%+v calls=%d", got, calls.Load())
			}
		})
	}
}

func TestForbiddenConfiguration(t *testing.T) {
	for _, count := range []int{-1, 0, 2, 9, 10} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			c := shippedConfiguration()
			c.Serve.ForbiddenRetries = count
			if err := c.validate(); (err == nil) != (count >= 0 && count <= 9) {
				t.Fatalf("validation: %v", err)
			}
			data, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			var round configuration
			if err = json.Unmarshal(data, &round); err != nil {
				t.Fatal(err)
			}
			if round.Serve.ForbiddenRetries != count {
				t.Fatal("configuration lost count")
			}
		})
	}
}

func TestForbiddenStartedAttemptError(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403) }))
	defer proxy.Close()
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": proxy.URL, "b": rotationEndpoint(t, "unused")}})
	h.proxies["b"] = failedFetcher{err: context.DeadlineExceeded}
	got := postOperation(t, h, `{"request":{"url":"http://fixture.invalid/page"}}`)
	if got.Code != 504 {
		t.Fatalf("service status=%d body=%s", got.Code, got.Body.String())
	}
}

func TestForbiddenBrowserBeforeSteps(t *testing.T) {
	for _, encoding := range []string{"", "base64"} {
		t.Run(encoding, func(t *testing.T) {
			browser := NewBrowserFetcher(browserExecutable(t), false)
			defer browser.Close()
			var first, second, clicks atomic.Int32
			deny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/page" {
					first.Add(1)
				}
				w.WriteHeader(403)
				_, _ = w.Write([]byte("denied"))
			}))
			defer deny.Close()
			allow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/action" {
					clicks.Add(1)
					w.WriteHeader(403)
					_, _ = w.Write([]byte("action refused"))
					return
				}
				if r.URL.Path == "/page" {
					second.Add(1)
				}
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte(`<html><button id="go" onclick="fetch('/action',{method:'POST'})">Go</button></html>`))
			}))
			defer allow.Close()
			h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": deny.URL, "b": allow.URL}})
			h.browserProxies["a"] = browserProxyFetcher{browser: browser, proxy: deny.URL}
			h.browserProxies["b"] = browserProxyFetcher{browser: browser, proxy: allow.URL}
			extra := `,"steps":[{"action":"click","selector":"#go","wait_for_response":{"method":"POST","url":"http://fixture.invalid/action","save_as":"action"}}],"result":{"type":"response_body","from":"action"}`
			if encoding != "" {
				extra = `,"body_encoding":"base64"`
			}
			got := decodeResult(t, postOperation(t, h, `{"mode":"browser","timeout_ms":30000,"request":{"url":"http://fixture.invalid/page"}`+extra+`}`))
			want := 403
			if encoding != "" {
				want = 200
			}
			if got.Status != want || first.Load() != 1 || second.Load() != 1 {
				t.Fatalf("result=%+v first=%d second=%d", got, first.Load(), second.Load())
			}
			if encoding == "" && clicks.Load() != 1 {
				t.Fatalf("clicks=%d", clicks.Load())
			}
		})
	}
}

func TestForbiddenBusyAlternativeKeepsResponse(t *testing.T) {
	deny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403); _, _ = w.Write([]byte("denied")) }))
	defer deny.Close()
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": deny.URL, "b": rotationEndpoint(t, "unexpected")}})
	occupied := Operation{Proxy: "b", Mode: "plain"}
	release, err := h.rotation.reserve(&occupied)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	got := decodeResult(t, postOperation(t, h, `{"request":{"url":"http://fixture.invalid/page"}}`))
	if got.Status != 403 || got.Body != "denied" {
		t.Fatalf("result=%+v", got)
	}
}

func TestForbiddenBudgetDoesNotStartAlternative(t *testing.T) {
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": rotationEndpoint(t, "unused"), "b": rotationEndpoint(t, "unexpected")}})
	op, err := decodeOperation(strings.NewReader(`{"request":{"url":"http://fixture.invalid/page"}}`))
	if err != nil {
		t.Fatal(err)
	}
	release, err := h.reserveProxy(&op)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	first := &sequenceFetcher{results: []Result{{Status: 403, Body: "denied"}}}
	got, err := h.fetchForbidden(ctx, op, "", first)
	if err != nil || got.Status != 403 || got.Body != "denied" {
		t.Fatalf("result=%+v err=%v", got, err)
	}
}

func TestForbiddenBrowserBytesChallenge(t *testing.T) {
	for _, body := range []string{"just a moment", "ordinary chunked refusal"} {
		t.Run(body, func(t *testing.T) {
			browser := NewBrowserFetcher(browserExecutable(t), false)
			defer browser.Close()
			deny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(403)
				if body == "ordinary chunked refusal" {
					if err := http.NewResponseController(w).Flush(); err != nil {
						t.Error(err)
						return
					}
				}
				_, _ = w.Write([]byte(body))
			}))
			defer deny.Close()
			var alternatives atomic.Int32
			allow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				alternatives.Add(1)
				_, _ = w.Write([]byte("unexpected"))
			}))
			defer allow.Close()
			h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": deny.URL, "b": allow.URL}})
			h.browserProxies["a"] = browserProxyFetcher{browser: browser, proxy: deny.URL}
			h.browserProxies["b"] = browserProxyFetcher{browser: browser, proxy: allow.URL}
			got := decodeResult(t, postOperation(t, h, `{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":"http://fixture.invalid/page"}}`))
			if got.Status != 403 || got.Body != "" || alternatives.Load() != 0 {
				t.Fatalf("result=%+v alternatives=%d", got, alternatives.Load())
			}
		})
	}
}

func TestForbiddenBrowserBytesWithoutRecovery(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		retries     int
	}{
		{"no alternative", "", 2}, {"pinned", `,"proxy":"a"`, 2}, {"disabled", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			browser := NewBrowserFetcher(browserExecutable(t), false)
			defer browser.Close()
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(403)
				_, _ = w.Write([]byte("denied"))
			}))
			defer proxy.Close()
			h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": proxy.URL}, forbiddenRetries: &tc.retries})
			h.browserProxies["a"] = browserProxyFetcher{browser: browser, proxy: proxy.URL}
			got := decodeResult(t, postOperation(t, h, `{"mode":"browser","body_encoding":"base64","timeout_ms":10000,"request":{"url":"http://fixture.invalid/page"}`+tc.extra+`}`))
			if got.Status != 403 || got.Body != "" {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}

type refusalAdmissionFetcher struct {
	rotation       *proxyRotation
	cancel         context.CancelFunc
	admitted, busy bool
}

func (f *refusalAdmissionFetcher) Fetch(ctx context.Context, _ Operation) (Result, error) {
	admission, _ := ctx.Value(forbiddenBodyKey{}).(func() bool)
	f.admitted = admission != nil && admission()
	other := Operation{Mode: "browser"}
	release, err := f.rotation.reserve(&other)
	f.busy = errors.Is(err, errNoFreeProxy)
	if release != nil {
		release()
	}
	if f.cancel != nil {
		f.cancel()
		return Result{}, context.Canceled
	}
	return Result{Status: 403}, nil
}

func TestForbiddenByteAdmissionReleasesAlternative(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		t.Run(fmt.Sprint(canceled), func(t *testing.T) {
			h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": rotationEndpoint(t, "unused"), "b": rotationEndpoint(t, "unused")}})
			op, err := decodeOperation(strings.NewReader(`{"mode":"browser","body_encoding":"base64","request":{"url":"http://fixture.invalid/page"}}`))
			if err != nil {
				t.Fatal(err)
			}
			release, err := h.reserveProxy(&op)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			first := &refusalAdmissionFetcher{rotation: h.rotation}
			if canceled {
				first.cancel = cancel
			}
			_, _ = h.fetchForbidden(ctx, op, "", first)
			other := Operation{Mode: "browser"}
			again, err := h.rotation.reserve(&other)
			if again != nil {
				defer again()
			}
			if !first.admitted || !first.busy || err != nil {
				t.Fatalf("admitted=%v busy=%v err=%v", first.admitted, first.busy, err)
			}
		})
	}
}

func TestForbiddenPlainBytesChallenge(t *testing.T) {
	deny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(403)
		_, _ = w.Write([]byte("just a moment"))
	}))
	defer deny.Close()
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": deny.URL, "b": rotationEndpoint(t, "unexpected")}})
	got := decodeResult(t, postOperation(t, h, `{"body_encoding":"base64","request":{"url":"http://fixture.invalid/page"}}`))
	if got.Status != 403 {
		t.Fatalf("result=%+v", got)
	}
}

func TestForbiddenOperationValidation(t *testing.T) {
	for _, value := range []string{"-1", "10", "1.5", "true", `"4"`} {
		t.Run(value, func(t *testing.T) {
			h := rotationHandler(t, proxyConfig{})
			got := postOperation(t, h, `{"request":{"url":"http://fixture.invalid/page"},"forbidden_retries":`+value+`}`)
			if got.Code != 400 {
				t.Fatalf("status=%d body=%s", got.Code, got.Body.String())
			}
		})
	}
}
