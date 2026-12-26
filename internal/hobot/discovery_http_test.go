package hobot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func discoveryHandlerFixture(t *testing.T, c configuration) *FetchHandler {
	t.Helper()
	routes, err := c.proxyConfig().routes()
	if err != nil {
		t.Fatal(err)
	}
	h, closeAll, err := assembleExecutors(solverConfig{}, false, c.Serve.HostConcurrency, c.Serve.PlainBase64Limit, hostCircuitConfig{}, c.proxyConfig(), routes)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeAll)
	h.discoveryCapture = testBrowserHeaders
	return h
}

func discoveryHTTP(t *testing.T, h *FetchHandler, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/discover", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestDiscoverHTTPValidationBeforeIO(t *testing.T) {
	h := discoveryHandlerFixture(t, shippedConfiguration())
	var calls atomic.Int32
	h.discoveryCapture = func(context.Context, string) (map[string]string, error) {
		calls.Add(1)
		return nil, errors.New("unexpected capture")
	}
	for _, body := range []string{
		`null`, `[]`, `{}`, `{"url":null}`, `{"url":"file:///tmp/no"}`, `{"url":"http://name:secret@example.test/"}`, `{"url":"http://example.test/?token=secret"}`,
		`{"url":"http://example.test/","transport":"browser"}`, `{"url":"http://example.test/","transport":""}`, `{"url":"http://example.test/","transport":null}`,
		`{"url":"http://example.test/","proxy_limit":null}`, `{"url":"http://example.test/","proxy_limit":-1}`, `{"url":"http://example.test/","proxy_limit":257}`, `{"url":"http://example.test/","proxy_limit":1.5}`,
		`{"url":"http://example.test/","contains":[]}`, `{"url":"http://example.test/","contains":""}`, `{"url":"http://example.test/","contains":null}`,
		`{"url":"http://example.test/","matches":"[secret"}`, `{"url":"http://example.test/","matches":{}}`,
		`{"url":"http://example.test/","endpoint":"secret"}`, `{"url":"http://example.test/","URL":"http://secret.test/"}`, `{"url":"http://example.test/"} {}`,
	} {
		t.Run(body, func(t *testing.T) {
			w := discoveryHTTP(t, h, body)
			if w.Code != 400 || strings.Contains(w.Body.String(), "secret") {
				t.Fatalf("HTTP %d: %s", w.Code, w.Body)
			}
		})
	}
	if calls.Load() != 0 {
		t.Fatalf("capture called %d times", calls.Load())
	}
	if w := discoveryHTTP(t, h, `{"url":"http://example.test/","contains":"`+strings.Repeat("a", maxInput)+`"}`); w.Code != 413 {
		t.Fatalf("HTTP %d", w.Code)
	}
}

func TestDiscoverHTTPCompletedVerdicts(t *testing.T) {
	for _, tc := range []struct {
		name, body, contains, matches string
		status                        int
		direct                        bool
	}{
		{"matching", "pear orchard", "pear", "^pear", 200, true},
		{"and substring", "pear orchard", "missing", "pear", 200, false},
		{"and regexp", "pear orchard", "pear", "^orchard", 200, false},
		{"empty", "", "", "", 200, false},
		{"refusal", "pear", "", "", 403, false},
		{"status", "pear", "", "", 500, false},
		{"challenge", "just a moment", "", "", 200, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer fixture.Close()
			h := discoveryHandlerFixture(t, shippedConfiguration())
			payload := map[string]any{"url": fixture.URL}
			if tc.contains != "" {
				payload["contains"] = tc.contains
			}
			if tc.matches != "" {
				payload["matches"] = tc.matches
			}
			data, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			w := discoveryHTTP(t, h, string(data))
			want := fmt.Sprintf("{\"proxies\":[],\"direct\":%t}\n", tc.direct)
			if w.Code != 200 || w.Body.String() != want {
				t.Fatalf("HTTP %d: %s, want %s", w.Code, w.Body, want)
			}
		})
	}
}

func TestDiscoverHTTPProfileRoutes(t *testing.T) {
	east := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer east.Close()
	west := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer west.Close()
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer direct.Close()
	for _, tc := range []struct {
		name       string
		limit      *int
		override   string
		directLast bool
		want       string
	}{
		{"direct default", nil, "", false, `{"proxies":[],"direct":true}`},
		{"inherit one", new(1), "", false, `{"proxies":["east"],"direct":false}`},
		{"zero overrides one", new(1), `,"proxy_limit":0`, true, `{"proxies":["east","west"],"direct":true}`},
		{"one overrides all", new(0), `,"proxy_limit":1`, false, `{"proxies":["east"],"direct":false}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := shippedConfiguration()
			c.Proxies = map[string]string{"east": east.URL, "east_duplicate": east.URL, "west": west.URL, "down": "http://127.0.0.1:1"}
			c.Diagnose.ProxyLimit = tc.limit
			c.Diagnose.DirectLast = tc.directLast
			h := discoveryHandlerFixture(t, c)
			w := discoveryHTTP(t, h, `{"url":"`+direct.URL+`","contains":"pear"`+tc.override+`}`)
			if w.Code != 200 || strings.TrimSpace(w.Body.String()) != tc.want {
				t.Fatalf("HTTP %d: %s", w.Code, w.Body)
			}
			if h.discovery.ProxyLimit != tc.limit {
				t.Fatal("request changed service profile")
			}
		})
	}
}

func TestDiscoverHTTPRedirectSupersedesMatches(t *testing.T) {
	// The first proxy matches the original target. The second confirms a new
	// target; replay on the first proxy now mismatches and its old success is ignored.
	east := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			_, _ = io.WriteString(w, "pear")
		} else {
			_, _ = io.WriteString(w, "plum")
		}
	}))
	defer east.Close()
	west := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "http://example.test/new", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "pear")
	}))
	defer west.Close()
	c := shippedConfiguration()
	c.Proxies = map[string]string{"east": east.URL, "west": west.URL}
	c.Diagnose.ProxyLimit = new(0)
	w := discoveryHTTP(t, discoveryHandlerFixture(t, c), `{"url":"http://example.test/old","contains":"pear"}`)
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"proxies":["west"],"direct":false}` {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body)
	}
}

func TestDiscoverHTTPInfrastructureErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(*FetchHandler)
		status int
	}{
		{"capture", func(h *FetchHandler) {
			h.discoveryCapture = func(context.Context, string) (map[string]string, error) { return nil, errors.New("secret capture") }
		}, 502},
		{"global capacity", func(h *FetchHandler) { h.slots = make(chan struct{}, 1); h.slots <- struct{}{} }, 503},
		{"browser capacity", func(h *FetchHandler) { h.discoverySlots = make(chan struct{}, 1); h.discoverySlots <- struct{}{} }, 503},
		{"budget", func(h *FetchHandler) {
			h.discovery.Budget.Duration = time.Millisecond
			h.discoveryCapture = func(ctx context.Context, _ string) (map[string]string, error) { <-ctx.Done(); return nil, ctx.Err() }
		}, 504},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := discoveryHandlerFixture(t, shippedConfiguration())
			tc.setup(h)
			w := discoveryHTTP(t, h, `{"url":"http://127.0.0.1:1"}`)
			if w.Code != tc.status || strings.Contains(w.Body.String(), "secret") {
				t.Fatalf("HTTP %d: %s", w.Code, w.Body)
			}
		})
	}
	h := discoveryHandlerFixture(t, shippedConfiguration())
	if w := discoveryHTTP(t, h, `{"url":"http://127.0.0.1:1/"}`); w.Code != 502 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body)
	}
}

func TestDiscoverHTTPRouteTransportFailure(t *testing.T) {
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "short")
	}))
	defer broken.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer good.Close()
	for _, mixed := range []bool{false, true} {
		t.Run(fmt.Sprint(mixed), func(t *testing.T) {
			c := shippedConfiguration()
			c.Proxies = map[string]string{"broken": broken.URL}
			if mixed {
				c.Proxies["good"] = good.URL
			}
			c.Diagnose.ProxyLimit = new(0)
			w := discoveryHTTP(t, discoveryHandlerFixture(t, c), `{"url":"http://example.test/"}`)
			if mixed {
				if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"proxies":["good"],"direct":false}` {
					t.Fatalf("HTTP %d: %s", w.Code, w.Body)
				}
			} else if w.Code != 502 {
				t.Fatalf("HTTP %d: %s", w.Code, w.Body)
			}
		})
	}
}

func TestDiscoverHTTPRealCapture(t *testing.T) {
	browserExecutable(t)
	var hits atomic.Int32
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if !strings.Contains(r.UserAgent(), "Chrome/") {
			t.Error("missing captured identity")
		}
		_, _ = io.WriteString(w, "pear")
	}))
	defer fixture.Close()
	c := shippedConfiguration()
	c.RequestDefaults.TimeoutMS = 20000
	h := discoveryHandlerFixture(t, c)
	h.discoveryCapture = nil
	w := discoveryHTTP(t, h, `{"url":"`+fixture.URL+`","contains":"pear"}`)
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"proxies":[],"direct":true}` || hits.Load() != 1 {
		t.Fatalf("HTTP %d: %s hits=%d", w.Code, w.Body, hits.Load())
	}
}

func TestDiscoverHTTPSharedFetchAdmission(t *testing.T) {
	for _, kind := range []string{"proxy", "host", "global"} {
		t.Run(kind, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				close(entered)
				<-release
				_, _ = io.WriteString(w, "pear")
			}))
			defer fixture.Close()
			c := shippedConfiguration()
			c.Serve.HostConcurrency = 1
			if kind == "proxy" {
				c.Proxies = map[string]string{"east": fixture.URL}
				c.Diagnose.ProxyLimit = new(0)
			}
			if kind == "global" {
				c.Serve.MaxConcurrency = 1
			}
			h := discoveryHandlerFixture(t, c)
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- discoveryHTTP(t, h, `{"url":"`+fixture.URL+`"}`) }()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				close(release)
				t.Fatal("discovery did not reach fixture")
			}
			r := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(`{"request":{"url":"`+fixture.URL+`"}}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			close(release)
			result := <-done
			if result.Code != 200 || w.Code != 503 {
				t.Fatalf("discovery=%d fetch=%d: %s", result.Code, w.Code, w.Body)
			}
		})
	}
}

func TestDiscoverHTTPHostAdmissionFromFetch(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = io.WriteString(w, "pear")
	}))
	defer fixture.Close()
	c := shippedConfiguration()
	c.Serve.HostConcurrency = 1
	h := discoveryHandlerFixture(t, c)
	done := make(chan struct{})
	go func() {
		defer close(done)
		r := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(`{"request":{"url":"`+fixture.URL+`"}}`))
		r.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(httptest.NewRecorder(), r)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("fetch did not reach fixture")
	}
	w := discoveryHTTP(t, h, `{"url":"`+fixture.URL+`"}`)
	close(release)
	<-done
	if w.Code != 503 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body)
	}
}

type discoveryDeadlineWriter struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (w *discoveryDeadlineWriter) SetWriteDeadline(deadline time.Time) error {
	w.deadline = deadline
	return nil
}

func TestDiscoverHTTPWriteDeadline(t *testing.T) {
	c := shippedConfiguration()
	c.Diagnose.Budget.Duration = 30 * time.Minute
	h := discoveryHandlerFixture(t, c)
	h.discoveryCapture = func(context.Context, string) (map[string]string, error) { return nil, errors.New("capture failed") }
	w := &discoveryDeadlineWriter{ResponseRecorder: httptest.NewRecorder()}
	r := httptest.NewRequest(http.MethodPost, "/discover", strings.NewReader(`{"url":"http://example.test/"}`))
	r.Header.Set("Content-Type", "application/json")
	before := time.Now()
	h.ServeHTTP(w, r)
	if w.deadline.Before(before.Add(30*time.Minute+5*time.Second)) || w.deadline.After(time.Now().Add(30*time.Minute+5*time.Second)) {
		t.Fatalf("deadline=%s", w.deadline)
	}
}

func TestDiscoverHTTPCancellationAfterMatch(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	east := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer east.Close()
	west := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { cancel(); <-r.Context().Done() }))
	defer west.Close()
	c := shippedConfiguration()
	c.Proxies = map[string]string{"east": east.URL, "west": west.URL}
	c.Diagnose.ProxyLimit = new(0)
	h := discoveryHandlerFixture(t, c)
	r := httptest.NewRequest(http.MethodPost, "/discover", strings.NewReader(`{"url":"http://example.test/"}`)).WithContext(ctx)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code == 200 || !strings.Contains(w.Body.String(), "canceled") {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body)
	}
}

func TestDiscoverHTTPNonmatchAlongsideNetworkFailure(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"refusal", "pear", 403}, {"empty", "", 200}, {"challenge", "just a moment", 200}, {"mismatch", "plum", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "100")
				_, _ = io.WriteString(w, "short")
			}))
			defer broken.Close()
			nonmatch := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer nonmatch.Close()
			c := shippedConfiguration()
			c.Proxies = map[string]string{"broken": broken.URL, "nonmatch": nonmatch.URL}
			c.Diagnose.ProxyLimit = new(0)
			w := discoveryHTTP(t, discoveryHandlerFixture(t, c), `{"url":"http://example.test/","contains":"pear"}`)
			if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"proxies":[],"direct":false}` {
				t.Fatalf("HTTP %d: %s", w.Code, w.Body)
			}
		})
	}
}

func TestDiscoverHTTPAllProxiesUnavailable(t *testing.T) {
	c := shippedConfiguration()
	c.Proxies = map[string]string{"down": "http://127.0.0.1:1"}
	c.Diagnose.ProxyLimit = new(0)
	w := discoveryHTTP(t, discoveryHandlerFixture(t, c), `{"url":"http://example.test/"}`)
	if w.Code != 503 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body)
	}
}

func TestDiscoverHTTPBudgetAfterMatch(t *testing.T) {
	east := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer east.Close()
	west := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer west.Close()
	c := shippedConfiguration()
	c.Proxies = map[string]string{"east": east.URL, "west": west.URL}
	c.Diagnose.ProxyLimit = new(0)
	c.Diagnose.Budget.Duration = 100 * time.Millisecond
	w := discoveryHTTP(t, discoveryHandlerFixture(t, c), `{"url":"http://example.test/"}`)
	if w.Code != 504 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body)
	}
}

func TestDiscoverHTTPUsesRequestDeadline(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer fixture.Close()
	c := shippedConfiguration()
	c.RequestDefaults.TimeoutMS = 25
	w := discoveryHTTP(t, discoveryHandlerFixture(t, c), `{"url":"`+fixture.URL+`"}`)
	if w.Code != 504 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body)
	}
}
