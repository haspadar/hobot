package hobot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func rotationHandler(t *testing.T, config proxyConfig) *FetchHandler {
	t.Helper()
	routes, err := config.routes()
	if err != nil {
		t.Fatal(err)
	}
	h, closeAll, err := assembleExecutors(solverConfig{}, false, 20, 1024, defaultHostCircuit, config, routes)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeAll)
	return h
}

func rotationEndpoint(t *testing.T, label string) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, label) }))
	t.Cleanup(s.Close)
	return s.URL
}

func TestAutomaticProxyRotation(t *testing.T) {
	src := rotationEndpoint(t, "source")
	first := rotationEndpoint(t, "first")
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": first, "b": first, "c": rotationEndpoint(t, "second")}})
	for _, want := range []string{"first", "second", "first"} {
		got := decodeResult(t, postOperation(t, h, fmt.Sprintf(`{"request":{"url":%q}}`, src)))
		if got.Body != want {
			t.Fatalf("body %q, want %q", got.Body, want)
		}
	}
}

func TestAutomaticProxyDirectReplay(t *testing.T) {
	src := rotationEndpoint(t, "source")
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"oak": rotationEndpoint(t, "proxy")}})
	_, op := discoveryOperation("plain", "", src)
	raw, err := json.Marshal(op)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeResult(t, postOperation(t, h, string(raw))); got.Body != "source" {
		t.Fatal(got)
	}
}

type heldProxy struct{ started chan struct{} }

func (f heldProxy) Fetch(ctx context.Context, o Operation) (Result, error) {
	if strings.HasSuffix(o.Requests[0].URL, "/hold") {
		close(f.started)
		<-ctx.Done()
		return Result{}, ctx.Err()
	}
	return Result{Status: 200, Body: "free"}, nil
}

func TestAutomaticProxyReservation(t *testing.T) {
	for _, route := range []string{"", `"proxy":"alias",`, `"proxy":"group",`} {
		t.Run(route, func(t *testing.T) {
			endpoint := rotationEndpoint(t, "unused")
			h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": endpoint, "alias": endpoint}, Pools: map[string][]string{"group": {"alias"}}})
			held := heldProxy{started: make(chan struct{})}
			h.proxies["a"], h.proxies["alias"] = held, held
			h.Plain = held
			stop := startHeldProxy(t, h, held, route)
			const ordinary = `{"request":{"url":"http://example.org/free"}}`
			if got := postOperation(t, h, ordinary); got.Code != 503 {
				t.Fatalf("busy status %d", got.Code)
			}
			stop()
			if got := decodeResult(t, postOperation(t, h, ordinary)); got.Body != "free" {
				t.Fatal(got)
			}
		})
	}
}

func TestAutomaticProxySkipsBusyAndStaysOnRedirect(t *testing.T) {
	var calls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/end", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "second")
	}))
	defer proxy.Close()
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": rotationEndpoint(t, "first"), "b": proxy.URL}})
	held := heldProxy{started: make(chan struct{})}
	h.proxies["a"] = held
	startHeldProxy(t, h, held, `"proxy":"a",`)
	got := decodeResult(t, postOperation(t, h, `{"request":{"url":"http://example.org/start"}}`))
	if got.Body != "second" || calls.Load() != 2 {
		t.Fatalf("body=%q calls=%d", got.Body, calls.Load())
	}
}

func TestAutomaticProxyBrowserCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name       string
		compatible bool
		want       int
	}{
		{"credentials only", false, 503}, {"compatible exit", true, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proxies := map[string]string{"a": "http://user:pass@127.0.0.1:8080"}
			if tc.compatible {
				proxies["b"] = "http://127.0.0.1:8081"
			}
			h := rotationHandler(t, proxyConfig{Proxies: proxies})
			browser := &modeRecordingFetcher{}
			h.browserProxies["b"] = browser
			h.Browser = failedFetcher{}
			out := postOperation(t, h, `{"mode":"browser","request":{"url":"http://example.org/"}}`)
			if out.Code != tc.want || browser.called != tc.compatible {
				t.Fatalf("status=%d called=%v", out.Code, browser.called)
			}
		})
	}
}

func startHeldProxy(t *testing.T, h *FetchHandler, held heldProxy, route string) func() {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	t.Cleanup(cancel)
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/fetch", strings.NewReader(`{`+route+`"request":{"url":"http://example.org/hold"}}`))
	req.Header.Set("Content-Type", "application/json")
	done := make(chan struct{})
	go func() { defer close(done); h.ServeHTTP(httptest.NewRecorder(), req) }()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop)
	select {
	case <-held.started:
	case <-ctx.Done():
		t.Fatal("request did not start")
	}
	return stop
}

func TestAutomaticProxyReturnsRefusalWithoutSwitching(t *testing.T) {
	denied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer denied.Close()
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": denied.URL, "b": rotationEndpoint(t, "second")}})
	const op = `{"request":{"url":"http://source.invalid/"}}`
	if got := decodeResult(t, postOperation(t, h, op)); got.Status != 403 {
		t.Fatal(got)
	}
	if got := decodeResult(t, postOperation(t, h, op)); got.Body != "second" {
		t.Fatal(got)
	}
}

func TestAutomaticProxyReleasedAfterFailure(t *testing.T) {
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": rotationEndpoint(t, "first")}})
	original := h.proxies["a"]
	h.proxies["a"] = failedFetcher{err: io.ErrUnexpectedEOF}
	const op = `{"request":{"url":"http://source.invalid/"}}`
	if got := postOperation(t, h, op); got.Code != 502 {
		t.Fatal(got.Code)
	}
	h.proxies["a"] = original
	if got := decodeResult(t, postOperation(t, h, op)); got.Body != "first" {
		t.Fatal(got)
	}
}
