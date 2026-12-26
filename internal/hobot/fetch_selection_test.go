package hobot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type selectionFetchFunc func(context.Context, Operation) (Result, error)

func (f selectionFetchFunc) Fetch(ctx context.Context, o Operation) (Result, error) { return f(ctx, o) }

func TestFetchSelectionValidationBeforeIO(t *testing.T) {
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": "http://127.0.0.1:8081", "alias": "http://127.0.0.1:8081", "b": "http://user:secret@127.0.0.1:8082"}, Pools: map[string][]string{"group": {"a"}}})
	var calls atomic.Int32
	spy := selectionFetchFunc(func(context.Context, Operation) (Result, error) {
		calls.Add(1)
		return Result{}, errors.New("unexpected request")
	})
	h.Plain, h.Browser = spy, spy
	h.proxies["a"], h.proxies["b"], h.proxies["alias"] = spy, spy, spy
	h.discoveryCapture = func(context.Context, string) (map[string]string, error) {
		calls.Add(1)
		return nil, errors.New("unexpected capture")
	}
	for _, fields := range []string{
		`"proxies":null`, `"proxies":[]`, `"proxies":"secret"`, `"proxies":[null]`, `"proxies":[""]`, `"proxies":["a","a"]`, `"proxies":["a","alias"]`, `"proxies":["group"]`, `"proxies":["secret"]`,
		`"proxy":"","proxies":["a"]`, `"proxy":"a","proxies":["a"]`, `"proxy":null,"proxies":["a"]`, `"proxy":"","discover":true`, `"proxy":"a","discover":{}`, `"proxies":["a"],"discover":true`,
		`"discover":null`, `"discover":[]`, `"discover":"secret"`, `"discover":{"ttl":""}`, `"discover":{"ttl":"-1s"}`, `"discover":{"ttl":"secret"}`, `"discover":{"ttl":0}`, `"discover":{"ttl":null}`,
		`"discover":{"contains":""}`, `"discover":{"contains":null}`, `"discover":{"matches":"[secret"}`, `"discover":{"matches":false}`, `"discover":{"unknown":"secret"}`, `"discover":{"ttl":"1h","TTL":"2h"}`,
		`"mode":"browser","discover":true`, `"mode":"browser","proxies":["b"]`,
	} {
		t.Run(fields, func(t *testing.T) {
			got := postOperation(t, h, `{"request":{"url":"http://fixture.invalid/page"},`+fields+`}`)
			if got.Code != 400 || strings.Contains(got.Body.String(), "secret") {
				t.Fatalf("status=%d body=%s", got.Code, got.Body)
			}
		})
	}
	for _, request := range []string{`"request":{"url":"http://fixture.invalid/?token=secret"}`, `"request":{"url":"http://user:secret@fixture.invalid/"}`, `"request":{"url":"http://fixture.invalid/","method":"HEAD"}`, `"request":{"url":"http://fixture.invalid/","body":null}`, `"request":{"url":"http://fixture.invalid/","method":"POST"}`, `"requests":[{"url":"http://fixture.invalid/"},{"url":"http://fixture.invalid/two"}]`} {
		if got := postOperation(t, h, `{"discover":true,`+request+`}`); got.Code != 400 {
			t.Fatalf("status=%d body=%s", got.Code, got.Body)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("I/O calls=%d", calls.Load())
	}
}

func TestFetchSelectionSensitiveQuery(t *testing.T) {
	for _, query := range []string{"auth=pear", "KEY=pear", "%61uth=pear", "api-key=pear", "bad=%xx", "key=pear;page=2"} {
		t.Run(query, func(t *testing.T) {
			_, err := decodeOperation(strings.NewReader(`{"discover":true,"request":{"url":"http://fixture.invalid/?` + query + `"}}`))
			if err == nil || strings.Contains(err.Error(), "pear") {
				t.Fatalf("validation error=%v", err)
			}
		})
	}
}

func TestFetchSelectionRotationAndAliases(t *testing.T) {
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": rotationEndpoint(t, "outside"), "b": rotationEndpoint(t, "bee"), "c": rotationEndpoint(t, "see")}})
	h.routes.endpoints["z"] = h.routes.endpoints["b"]
	h.rotation.byName["z"] = h.rotation.byName["b"]
	h.proxies["z"] = h.proxies["b"]
	for _, want := range []string{"bee", "see", "bee"} {
		got := decodeResult(t, postOperation(t, h, `{"proxies":["z","c"],"discover":false,"request":{"url":"http://fixture.invalid/page"}}`))
		if got.Body != want {
			t.Fatalf("body=%q want=%q", got.Body, want)
		}
	}
}

func TestFetchSelectionForbiddenBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		want        int32
	}{
		{"ordinary", "", 2}, {"disabled", `,"retry":false`, 1}, {"policy", `,"retry_policy":{"attempts":3,"backoff_ms":1}`, 1}, {"budget", `,"forbidden_retries":0`, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			deny := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.WriteHeader(403)
				_, _ = io.WriteString(w, "refused")
			}))
			defer deny.Close()
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.WriteHeader(403)
				_, _ = io.WriteString(w, "refused")
			}))
			defer other.Close()
			h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": rotationEndpoint(t, "outside"), "b": deny.URL, "c": other.URL}})
			got := decodeResult(t, postOperation(t, h, `{"proxies":["b","c"],"request":{"url":"http://fixture.invalid/"}`+tc.extra+`}`))
			if got.Status != 403 || hits.Load() != tc.want {
				t.Fatalf("result=%+v hits=%d", got, hits.Load())
			}
		})
	}
}

func TestFetchSelectionSharedOccupancy(t *testing.T) {
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": rotationEndpoint(t, "outside"), "b": rotationEndpoint(t, "bee")}})
	occupied := Operation{Proxy: "b", Mode: "plain"}
	release, err := h.rotation.reserve(&occupied)
	if err != nil {
		t.Fatal(err)
	}
	got := postOperation(t, h, `{"proxies":["b"],"request":{"url":"http://fixture.invalid/"}}`)
	release()
	if got.Code != 503 {
		t.Fatalf("status=%d body=%s", got.Code, got.Body)
	}
	if again := decodeResult(t, postOperation(t, h, `{"proxies":["b"],"request":{"url":"http://fixture.invalid/"}}`)); again.Body != "bee" {
		t.Fatal(again)
	}
}

func TestFetchSelectionDiscoveryContract(t *testing.T) {
	var diagnostic, ordinary, direct, captures atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer private" {
			ordinary.Add(1)
			if r.Header.Get("X-Private") != "private" || r.Header.Get("Cookie") != "private=1" {
				t.Error("fetch lost caller headers")
			}
		} else {
			diagnostic.Add(1)
			if r.Header.Get("X-Private") != "" || r.Header.Get("Cookie") != "" {
				t.Error("diagnostics forwarded caller headers")
			}
		}
		_, _ = io.WriteString(w, "pear orchard")
	}))
	defer fixture.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { direct.Add(1); _, _ = io.WriteString(w, "unexpected") }))
	defer source.Close()
	c := shippedConfiguration()
	c.Proxies = map[string]string{"a": fixture.URL}
	c.Serve.MaxConcurrency = 1
	c.Diagnose.DirectLast = true
	c.Diagnose.ProxyLimit = new(1)
	h := discoveryHandlerFixture(t, c)
	h.discoveryCapture = func(ctx context.Context, url string) (map[string]string, error) {
		captures.Add(1)
		return testBrowserHeaders(ctx, url)
	}
	for _, path := range []string{"/one", "/two"} {
		got := decodeResult(t, postOperation(t, h, fmt.Sprintf(`{"discover":{"ttl":"6h","contains":"pear","matches":"orchard$"},"request":{"url":%q,"headers":{"Authorization":"Bearer private","X-Private":"private","Cookie":"private=1"}}}`, source.URL+path)))
		if got.Body != "pear orchard" {
			t.Fatal(got)
		}
	}
	if diagnostic.Load() != 1 || ordinary.Load() != 2 || direct.Load() != 0 || captures.Load() != 1 {
		t.Fatalf("diagnostic=%d fetch=%d direct=%d capture=%d", diagnostic.Load(), ordinary.Load(), direct.Load(), captures.Load())
	}
	if !h.discovery.DirectLast || *h.discovery.ProxyLimit != 1 {
		t.Fatal("changed discovery profile")
	}
}

func TestFetchSelectionDiscoveryEmptyAndConditions(t *testing.T) {
	for _, fields := range []string{`true`, `{"contains":"missing"}`, `{"matches":"^missing"}`} {
		t.Run(fields, func(t *testing.T) {
			c := shippedConfiguration()
			if fields != "true" {
				c.Proxies = map[string]string{"a": rotationEndpoint(t, "pear")}
			}
			h := discoveryHandlerFixture(t, c)
			got := postOperation(t, h, `{"discover":`+fields+`,"request":{"url":"http://fixture.invalid/"}}`)
			if got.Code != 503 || !strings.Contains(got.Body.String(), "proxy") {
				t.Fatalf("status=%d body=%s", got.Code, got.Body)
			}
		})
	}
}

func TestFetchSelectionDiscoveryCacheKey(t *testing.T) {
	base, err := decodeOperation(strings.NewReader(`{"discover":true,"request":{"url":"http://example.test/a"}}`))
	if err != nil {
		t.Fatal(err)
	}
	original := fetchDiscoveryCacheKey(base)
	for _, tc := range []struct {
		url  string
		same bool
	}{
		{"http://EXAMPLE.test:80/b?x=1", true}, {"http://example.test./c", true}, {"https://example.test/a", false}, {"http://example.test:8080/a", false}, {"http://other.test/a", false},
	} {
		o := base
		o.Requests = append([]Request(nil), base.Requests...)
		o.Requests[0].URL = tc.url
		if (fetchDiscoveryCacheKey(o) == original) != tc.same {
			t.Fatalf("key equivalence for %s", tc.url)
		}
	}
	o := base
	o.Discover.Contains = new("pear")
	if fetchDiscoveryCacheKey(o) == original {
		t.Fatal("conditions did not isolate cache")
	}
	o = base
	o.Discover.TTL = "6h"
	if fetchDiscoveryCacheKey(o) == original {
		t.Fatal("TTL did not isolate cache")
	}
}

func TestFetchSelectionWireRoundTrip(t *testing.T) {
	for _, fields := range []string{`"proxies":["a"]`, `"discover":true`, `"discover":{"ttl":"6h","contains":"pear"}`} {
		op, err := decodeOperation(strings.NewReader(`{"request":{"url":"http://fixture.invalid/"},` + fields + `}`))
		if err != nil {
			t.Fatal(err)
		}
		op.Proxy = "a"
		op.selectedRoute = true
		data, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		round, err := decodeOperation(strings.NewReader(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		if round.Proxy != "" || !reflect.DeepEqual(round.Proxies, op.Proxies) || !reflect.DeepEqual(round.Discover, op.Discover) {
			t.Fatalf("roundtrip=%s", data)
		}
	}
}

func TestFetchSelectionDiscoverySeparateBudgets(t *testing.T) {
	c := shippedConfiguration()
	c.Proxies = map[string]string{"a": rotationEndpoint(t, "pear")}
	c.Diagnose.Budget.Duration = time.Hour
	h := discoveryHandlerFixture(t, c)
	var diagnosticBudget, fetchBudget time.Duration
	h.discoveryCapture = func(ctx context.Context, _ string) (map[string]string, error) {
		deadline, _ := ctx.Deadline()
		diagnosticBudget = time.Until(deadline)
		return testBrowserHeaders(ctx, "")
	}
	h.proxies["a"] = selectionFetchFunc(func(ctx context.Context, _ Operation) (Result, error) {
		deadline, _ := ctx.Deadline()
		fetchBudget = time.Until(deadline)
		return Result{Status: 200, Body: "pear"}, nil
	})
	w := &discoveryDeadlineWriter{ResponseRecorder: httptest.NewRecorder()}
	r := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(`{"discover":true,"timeout_ms":1000,"request":{"url":"http://fixture.invalid/"}}`))
	r.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(w, r)
	if w.Code != 200 || diagnosticBudget < 5*time.Second || fetchBudget <= 0 || fetchBudget > time.Second {
		t.Fatalf("status=%d diagnostic=%s fetch=%s body=%s", w.Code, diagnosticBudget, fetchBudget, w.Body)
	}
	if time.Until(w.deadline) > 6*time.Second {
		t.Fatal("fetch did not reset response deadline")
	}
}

func TestFetchSelectionBrowserBytesReserveOnlySelected(t *testing.T) {
	for _, allowAlternative := range []bool{false, true} {
		t.Run(fmt.Sprint(allowAlternative), func(t *testing.T) {
			h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": rotationEndpoint(t, "outside"), "b": rotationEndpoint(t, "bee"), "c": rotationEndpoint(t, "see")}})
			selected := `["b"]`
			if allowAlternative {
				selected = `["b","c"]`
			}
			op, err := decodeOperation(strings.NewReader(`{"proxies":` + selected + `,"mode":"browser","body_encoding":"base64","request":{"url":"http://fixture.invalid/"}}`))
			if err != nil {
				t.Fatal(err)
			}
			release, err := h.reserveProxy(&op)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			var admitted bool
			first := selectionFetchFunc(func(ctx context.Context, _ Operation) (Result, error) {
				admission, _ := ctx.Value(forbiddenBodyKey{}).(func() bool)
				admitted = admission != nil && admission()
				h.rotation.mu.Lock()
				outsideActive := h.rotation.byName["a"].active
				h.rotation.mu.Unlock()
				if outsideActive != 0 {
					t.Error("base64 classification reserved outside endpoint")
				}
				return Result{Status: 403}, nil
			})
			_, _ = h.fetchForbidden(t.Context(), op, "", first)
			if admitted != allowAlternative {
				t.Fatalf("admitted=%v want=%v", admitted, allowAlternative)
			}
			h.rotation.mu.Lock()
			active := h.rotation.byName["c"].active
			h.rotation.mu.Unlock()
			if active != 0 {
				t.Fatal("classification reservation leaked")
			}
		})
	}
}

func TestFetchSelectionBrowserBytesLocal(t *testing.T) {
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	var outside, denied, allowed atomic.Int32
	fixture := func(count *atomic.Int32, status int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Hostname() != "fixture.invalid" || r.URL.Path != "/page" {
				http.NotFound(w, r)
				return
			}
			count.Add(1)
			w.WriteHeader(status)
			_, _ = io.WriteString(w, "pear")
		}))
	}
	a, b, c := fixture(&outside, 200), fixture(&denied, 403), fixture(&allowed, 200)
	defer a.Close()
	defer b.Close()
	defer c.Close()
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": a.URL, "b": b.URL, "c": c.URL}})
	h.browserProxies["b"] = browserProxyFetcher{browser: browser, proxy: b.URL}
	h.browserProxies["c"] = browserProxyFetcher{browser: browser, proxy: c.URL}
	got := decodeResult(t, postOperation(t, h, `{"proxies":["b","c"],"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":"http://fixture.invalid/page"}}`))
	if got.Status != 200 || discoveryBody(got) != "pear" || outside.Load() != 0 || denied.Load() != 1 || allowed.Load() != 1 {
		t.Fatalf("result=%+v outside=%d denied=%d allowed=%d", got, outside.Load(), denied.Load(), allowed.Load())
	}
}

func TestFetchSelectionDiscoveryExplicitOverallDeadline(t *testing.T) {
	c := shippedConfiguration()
	c.Proxies = map[string]string{"a": rotationEndpoint(t, "pear")}
	c.Diagnose.Budget.Duration = time.Hour
	h := discoveryHandlerFixture(t, c)
	h.discoveryCapture = func(ctx context.Context, _ string) (map[string]string, error) { <-ctx.Done(); return nil, ctx.Err() }
	got := postOperation(t, h, `{"discover":true,"retry_policy":{"attempts":1,"backoff_ms":1},"overall_timeout_ms":20,"request":{"url":"http://fixture.invalid/"}}`)
	if got.Code != 504 {
		t.Fatalf("status=%d body=%s", got.Code, got.Body)
	}
}

func TestFetchSelectionColdDiscoverySkipsBusyEndpoint(t *testing.T) {
	for _, freeMatches := range []bool{false, true} {
		t.Run(fmt.Sprint(freeMatches), func(t *testing.T) {
			c := shippedConfiguration()
			freeBody := "plum"
			if freeMatches {
				freeBody = "pear"
			}
			c.Proxies = map[string]string{"a": rotationEndpoint(t, "occupied"), "b": rotationEndpoint(t, freeBody)}
			h := discoveryHandlerFixture(t, c)
			occupied := Operation{Proxy: "a", Mode: "plain"}
			release, err := h.rotation.reserve(&occupied)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			got := postOperation(t, h, `{"discover":{"contains":"pear"},"request":{"url":"http://fixture.invalid/"}}`)
			if freeMatches {
				if result := decodeResult(t, got); result.Body != "pear" {
					t.Fatal(result)
				}
			} else if got.Code != 503 || !strings.Contains(got.Body.String(), "free compatible proxy") {
				t.Fatalf("status=%d body=%s", got.Code, got.Body)
			}
		})
	}
}

func TestFetchSelectionDiscoveryRetainsCapturedIdentity(t *testing.T) {
	for _, credentialed := range []bool{false, true} {
		t.Run(fmt.Sprint(credentialed), func(t *testing.T) {
			var hits, captures atomic.Int32
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := hits.Add(1)
				expected := "Chrome/fixture"
				if n == 4 {
					expected = "Caller/fixture"
				}
				if r.UserAgent() != expected || r.Header.Get("Accept") != "text/html" || r.Header.Get("Accept-Language") != "en-US" {
					w.WriteHeader(403)
					return
				}
				if credentialed && r.Header.Get("Proxy-Authorization") != "Basic dXNlcjpwYXNz" {
					t.Error("missing configured proxy credentials")
				}
				if n == 1 && (r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Private") != "") {
					t.Error("diagnostics forwarded private headers")
				}
				if n > 1 && r.Header.Get("Authorization") != "Bearer caller" {
					t.Error("fetch lost credentials")
				}
				_, _ = io.WriteString(w, "pear")
			}))
			defer fixture.Close()
			endpoint := fixture.URL
			if credentialed {
				endpoint = strings.Replace(endpoint, "http://", "http://user:pass@", 1)
			}
			c := shippedConfiguration()
			c.Proxies = map[string]string{"a": endpoint}
			h := discoveryHandlerFixture(t, c)
			h.discoveryCapture = func(context.Context, string) (map[string]string, error) {
				captures.Add(1)
				return map[string]string{"User-Agent": "Chrome/fixture", "Accept": "text/html", "Accept-Language": "en-US", "Cookie": "capture-private", "Authorization": "capture-private", "X-Private": "capture-private"}, nil
			}
			for i := range 3 {
				headers := map[string]string{"Authorization": "Bearer caller", "Cookie": "caller=1", "X-Private": "caller-private"}
				if i == 2 {
					headers["uSeR-aGeNt"] = "Caller/fixture"
				}
				request := map[string]any{"discover": true, "request": map[string]any{"url": fmt.Sprintf("http://fixture.invalid/page%d", i), "headers": headers}}
				data, err := json.Marshal(request)
				if err != nil {
					t.Fatal(err)
				}
				got := decodeResult(t, postOperation(t, h, string(data)))
				if got.Status != 200 || got.Body != "pear" {
					t.Fatalf("request=%d result=%+v", i, got)
				}
			}
			if hits.Load() != 4 || captures.Load() != 1 {
				t.Fatalf("requests=%d capture=%d", hits.Load(), captures.Load())
			}
			h.selectionCache.mu.Lock()
			defer h.selectionCache.mu.Unlock()
			for _, entry := range h.selectionCache.entries {
				if len(entry.headers) != 3 || entry.headers["User-Agent"] != "Chrome/fixture" {
					t.Fatalf("cached headers=%v", entry.headers)
				}
				if entry.size <= len(entry.names[0])+16 {
					t.Fatal("cache omitted header memory")
				}
			}
		})
	}
}

func TestFetchSelectionHeaderDefaultsDoNotMutateCaller(t *testing.T) {
	caller := map[string]string{"user-agent": "Caller/1", "aCcEpT": "", "Authorization": "private"}
	captured := map[string]string{"User-Agent": "Chrome/1", "Accept": "text/html", "Accept-Language": "en"}
	before := map[string]string{"user-agent": "Caller/1", "aCcEpT": "", "Authorization": "private"}
	merged := mergeDiscoveryHeaders(caller, captured)
	expected := map[string]string{"user-agent": "Caller/1", "aCcEpT": "", "Authorization": "private", "Accept-Language": "en"}
	if !reflect.DeepEqual(merged, expected) || !reflect.DeepEqual(caller, before) || captured["User-Agent"] != "Chrome/1" {
		t.Fatalf("merged=%v caller=%v captured=%v", merged, caller, captured)
	}
}

func TestFetchSelectionDiscoveryDelayConsumesBudgetBeforeIO(t *testing.T) {
	h := discoveryHandlerFixture(t, shippedConfiguration())
	var captures atomic.Int32
	h.discoveryCapture = func(context.Context, string) (map[string]string, error) {
		captures.Add(1)
		return nil, errors.New("unexpected capture")
	}
	got := postOperation(t, h, `{"discover":true,"timeout_ms":10,"delay_before_ms":100,"request":{"url":"http://fixture.invalid/"}}`)
	if got.Code != 504 || captures.Load() != 0 {
		t.Fatalf("status=%d capture=%d body=%s", got.Code, captures.Load(), got.Body)
	}
}

func TestFetchSelectionDiscoveryDelayBeforeColdAndWarmFetch(t *testing.T) {
	c := shippedConfiguration()
	c.Proxies = map[string]string{"a": rotationEndpoint(t, "pear")}
	h := discoveryHandlerFixture(t, c)
	var start time.Time
	h.discoveryCapture = func(ctx context.Context, target string) (map[string]string, error) {
		if time.Since(start) < 20*time.Millisecond {
			t.Error("diagnostics bypassed delay")
		}
		return testBrowserHeaders(ctx, target)
	}
	h.proxies["a"] = selectionFetchFunc(func(ctx context.Context, o Operation) (Result, error) {
		deadline, _ := ctx.Deadline()
		if o.DelayBeforeMS != 0 || time.Since(start) < 20*time.Millisecond || time.Until(deadline) > 480*time.Millisecond {
			t.Errorf("delay=%d elapsed=%s remaining=%s", o.DelayBeforeMS, time.Since(start), time.Until(deadline))
		}
		return Result{Status: 200, Body: "pear"}, nil
	})
	for range 2 {
		start = time.Now()
		got := decodeResult(t, postOperation(t, h, `{"discover":true,"timeout_ms":500,"delay_before_ms":20,"request":{"url":"http://fixture.invalid/"}}`))
		if got.Status != 200 {
			t.Fatal(got)
		}
	}
}

func TestFetchSelectionDiscoverySharesHostAdmission(t *testing.T) {
	var sourceCalls atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { sourceCalls.Add(1); _, _ = io.WriteString(w, "pear") }))
	defer fixture.Close()
	c := shippedConfiguration()
	c.Serve.HostConcurrency = 1
	c.Proxies = map[string]string{"a": fixture.URL}
	h := discoveryHandlerFixture(t, c)
	lease, err := h.policy.acquire(map[string]struct{}{"fixture.invalid": {}}, "a", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.release(noOutcome, nil)
	got := postOperation(t, h, `{"discover":true,"request":{"url":"http://fixture.invalid/"}}`)
	if got.Code != 503 || sourceCalls.Load() != 0 {
		t.Fatalf("status=%d source=%d body=%s", got.Code, sourceCalls.Load(), got.Body)
	}
}

func TestFetchSelectionDiscoveryCancellationReleasesAdmission(t *testing.T) {
	entered := make(chan struct{})
	sourceCancelled := make(chan struct{})
	var calls atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
			<-r.Context().Done()
			close(sourceCancelled)
			return
		}
		_, _ = io.WriteString(w, "pear")
	}))
	defer fixture.Close()
	c := shippedConfiguration()
	c.Serve.MaxConcurrency = 1
	c.Serve.HostConcurrency = 1
	c.Proxies = map[string]string{"a": fixture.URL}
	h := discoveryHandlerFixture(t, c)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(`{"discover":true,"request":{"url":"http://fixture.invalid/"}}`)).WithContext(ctx)
	r.Header.Set("Content-Type", "application/json")
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { w := httptest.NewRecorder(); h.ServeHTTP(w, r); done <- w }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("diagnostic did not start")
	}
	h.selectionCache.mu.Lock()
	var fill *fetchDiscoveryFill
	for _, f := range h.selectionCache.fills {
		fill = f
	}
	h.selectionCache.mu.Unlock()
	cancel()
	got := <-done
	select {
	case <-sourceCancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("last waiter did not cancel diagnostic")
	}
	if fill == nil {
		t.Fatal("missing active fill")
	}
	<-fill.done
	if got.Code != 502 || len(h.slots) != 0 {
		t.Fatalf("status=%d operation slots=%d", got.Code, len(h.slots))
	}
	h.rotation.mu.Lock()
	active := h.rotation.byName["a"].active
	h.rotation.mu.Unlock()
	if active != 0 {
		t.Fatalf("proxy slots=%d", active)
	}
	if again := decodeResult(t, postOperation(t, h, `{"discover":true,"request":{"url":"http://fixture.invalid/"}}`)); again.Status != 200 {
		t.Fatal(again)
	}
}
