package hobot

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSolverClearanceThroughExplicitProxy(t *testing.T) {
	for _, selection := range []string{`"solver":"flaresolverr"`, `"cloudflare":true`} {
		t.Run(selection, func(t *testing.T) {
			var proxyHits, solves atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				proxyHits.Add(1)
				if r.Header.Get("Cookie") != "cf_clearance=via-proxy" || r.UserAgent() != "proxy-ua" {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				_, _ = io.WriteString(w, "through-proxy")
			}))
			defer proxy.Close()
			solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				solves.Add(1)
				var input solverRequest
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					t.Error(err)
				}
				if input.Proxy == nil || input.Proxy.URL != proxy.URL || r.Header.Get("X-Proxy-Server") != proxy.URL {
					t.Errorf("solver request proxy=%+v header=%q", input.Proxy, r.Header.Get("X-Proxy-Server"))
				}
				_, _ = io.WriteString(w, `{"status":"ok","solution":{"userAgent":"proxy-ua","cookies":[{"name":"cf_clearance","value":"via-proxy"}]}}`)
			}))
			defer solver.Close()
			routes, err := (proxyConfig{Proxies: map[string]string{"edge": proxy.URL}}).routes()
			if err != nil {
				t.Fatal(err)
			}
			handler, closeAll, err := assembleExecutors(solverConfig{baseURL: solver.URL, named: []diagnosticSolver{{Name: "flaresolverr", URL: solver.URL}}, timeout: time.Second, attempts: 1}, false, 20, 1024, hostCircuitConfig{}, proxyConfig{}, routes)
			if err != nil {
				t.Fatal(err)
			}
			defer closeAll()
			payload := fmt.Sprintf(`{"proxy":"edge","request":{"url":"http://source.invalid/",%s}}`, selection)
			req := httptest.NewRequest(http.MethodPost, "/fetch", io.NopCloser(strings.NewReader(payload)))
			req.Header.Set("Content-Type", "application/json")
			out := httptest.NewRecorder()
			handler.ServeHTTP(out, req)
			var result Result
			if err := json.Unmarshal(out.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if out.Code != 200 || result.Status != 200 || result.Body != "through-proxy" || proxyHits.Load() != 1 || solves.Load() != 1 {
				t.Fatalf("response=%d %s proxy=%d solves=%d", out.Code, out.Body, proxyHits.Load(), solves.Load())
			}
		})
	}
}

func TestSolverClearanceDirectEgress(t *testing.T) {
	for _, selection := range []string{`"solver":"byparr"`, `"cloudflare":true`} {
		t.Run(selection, func(t *testing.T) {
			var proxyCalls, sourceCalls, solves atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				proxyCalls.Add(1)
				_, _ = io.WriteString(w, "proxied")
			}))
			defer proxy.Close()
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sourceCalls.Add(1)
				if r.Header.Get("Cookie") != "cf_clearance=direct" || r.UserAgent() != "fixture" {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				if r.URL.Path == "/start" {
					http.Redirect(w, r, "/done", http.StatusFound)
					return
				}
				_, _ = io.WriteString(w, "accepted")
			}))
			defer source.Close()
			solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				solves.Add(1)
				var input solverRequest
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					t.Error(err)
				}
				direct := &http.Transport{Proxy: nil}
				defer direct.CloseIdleConnections()
				req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, input.URL, nil)
				if err != nil {
					t.Error(err)
					return
				}
				req.Header.Set("Cookie", "cf_clearance=direct")
				req.Header.Set("User-Agent", "fixture")
				resp, err := (&http.Client{Transport: direct}).Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				_ = resp.Body.Close()
				if resp.StatusCode != 200 {
					t.Errorf("solver source status=%d", resp.StatusCode)
				}
				_, _ = io.WriteString(w, `{"status":"ok","solution":{"userAgent":"fixture","cookies":[{"name":"cf_clearance","value":"direct"}]}}`)
			}))
			defer solver.Close()
			// Model the effective environment proxy on the standard transport. This
			// avoids ProxyFromEnvironment's global cache and loopback bypass in tests.
			original := http.DefaultTransport
			standard, ok := original.(*http.Transport)
			if !ok {
				t.Fatal("default transport is not standard")
			}
			transport := standard.Clone()
			endpoint, err := url.Parse(proxy.URL)
			if err != nil {
				t.Fatal(err)
			}
			transport.Proxy = http.ProxyURL(endpoint)
			http.DefaultTransport = transport
			defer func() { http.DefaultTransport = original; transport.CloseIdleConnections() }()
			// Solver API itself uses loopback; bypass the modeled source proxy there.
			transport.Proxy = func(r *http.Request) (*url.URL, error) {
				if r.URL.Host == strings.TrimPrefix(solver.URL, "http://") {
					return nil, nil
				}
				return endpoint, nil
			}
			handler, closeAll, err := assembleExecutors(solverConfig{baseURL: solver.URL, named: []diagnosticSolver{{Name: "byparr", URL: solver.URL}}, timeout: time.Second, attempts: 1}, false, 20, 1024, hostCircuitConfig{}, proxyConfig{}, proxyRoutes{})
			if err != nil {
				t.Fatal(err)
			}
			defer closeAll()
			payload := fmt.Sprintf(`{"requests":[{"url":%q,%s},{"url":%q}]}`, source.URL+"/start", selection, source.URL+"/ordinary")
			req := httptest.NewRequest(http.MethodPost, "/fetch", io.NopCloser(strings.NewReader(payload)))
			req.Header.Set("Content-Type", "application/json")
			out := httptest.NewRecorder()
			handler.ServeHTTP(out, req)
			var result Result
			if err := json.Unmarshal(out.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if out.Code != 200 || result.Status != 200 || result.Body != "proxied" || proxyCalls.Load() != 1 || sourceCalls.Load() != 4 || solves.Load() != 1 {
				t.Fatalf("response=%d %s proxy=%d source=%d solves=%d", out.Code, out.Body, proxyCalls.Load(), sourceCalls.Load(), solves.Load())
			}
		})
	}
}
