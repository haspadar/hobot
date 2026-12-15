package hobot

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestTransportMissingSolverBeforeIO(t *testing.T) {
	for _, fingerprint := range []string{"", "chrome_154"} {
		for _, chain := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", fingerprint, chain), func(t *testing.T) {
				var calls atomic.Int32
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); _, _ = io.WriteString(w, "ok") }))
				defer upstream.Close()
				pool := newFingerprintPool()
				defer pool.close()
				h := &FetchHandler{Plain: &PlainFetcher{}, fingerprints: pool, policy: &hostPolicy{hosts: make(map[string]*hostState), concurrency: 20}}
				request := fmt.Sprintf(`"request":{"url":%q,"cloudflare":true}`, upstream.URL)
				if chain {
					request = fmt.Sprintf(`"requests":[{"url":%q},{"url":%q,"cloudflare":true}]`, upstream.URL, upstream.URL)
				}
				r := postOperation(t, h, fmt.Sprintf(`{%s,"tls_fingerprint":%q}`, request, fingerprint))
				if r.Code != 400 || calls.Load() != 0 {
					t.Fatalf("HTTP=%d calls=%d body=%s", r.Code, calls.Load(), r.Body)
				}
			})
		}
	}
}

func TestTransportAssemblyAppliesSolver(t *testing.T) {
	for _, fingerprint := range []string{"", "chrome_154"} {
		t.Run(fingerprint, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Cookie") != "cf_clearance=x" || r.UserAgent() != "ua" {
					t.Error("clearance identity missing")
				}
				_, _ = io.WriteString(w, "ok")
			}))
			defer upstream.Close()
			solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, `{"status":"ok","solution":{"userAgent":"ua","cookies":[{"name":"cf_clearance","value":"x"}]}}`)
			}))
			defer solver.Close()
			handler, closeAll, err := assembleExecutors(solverConfig{baseURL: solver.URL, timeout: time.Second, attempts: 1}, false, 20, 1024, defaultHostCircuit, proxyConfig{}, proxyRoutes{})
			if err != nil {
				t.Fatal(err)
			}
			defer closeAll()
			r := postOperation(t, handler, fmt.Sprintf(`{"request":{"url":%q,"cloudflare":true},"tls_fingerprint":%q}`, upstream.URL, fingerprint))
			if result := decodeResult(t, r); result.Body != "ok" {
				t.Fatalf("result=%+v", result)
			}
		})
	}
}
