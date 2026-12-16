package hobot

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetryPolicyNamedSolverCachedPass(t *testing.T) {
	for _, status := range []int{429, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var solves, calls atomic.Int32
			solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				solves.Add(1)
				_, _ = fmt.Fprint(w, `{"status":"ok","solution":{"cookies":[{"name":"cf_clearance","value":"pass"}],"userAgent":"fixture-agent"}}`)
			}))
			defer solver.Close()
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Cookie") != "cf_clearance=pass" || r.UserAgent() != "fixture-agent" {
					t.Error("missing solver credentials")
				}
				if calls.Add(1) == 1 {
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(status)
					return
				}
				_, _ = fmt.Fprint(w, "recovered")
			}))
			defer source.Close()
			h, closeAll, err := assembleExecutors(solverConfig{named: []diagnosticSolver{{Name: "fixture", URL: solver.URL}}, timeout: time.Second, attempts: 1}, false, 20, 1024, hostCircuitConfig{}, proxyConfig{}, proxyRoutes{})
			if err != nil {
				t.Fatal(err)
			}
			defer closeAll()
			out := postOperation(t, h, fmt.Sprintf(`{"request":{"url":%q,"solver":"fixture"},"retry_policy":{"attempts":2,"backoff_ms":1,"statuses":[429,503],"retry_after_5xx":true}}`, source.URL))
			result := decodeResult(t, out)
			if result.Status != 200 || result.Body != "recovered" || calls.Load() != 2 || solves.Load() != 1 {
				t.Fatalf("result=%+v calls=%d solves=%d", result, calls.Load(), solves.Load())
			}
		})
	}
}

func TestRetryPolicyNamedSolverValidation(t *testing.T) {
	for _, tc := range []struct {
		name, fields, request, extra string
		valid                        bool
	}{
		{"get", `"solver":"fixture"`, ``, ``, true},
		{"head", `"solver":"fixture"`, `,"method":"HEAD"`, ``, true},
		{"post", `"solver":"fixture"`, `,"method":"POST","body":"query"`, `,"read_only_post":true`, true},
		{"unsafe post", `"solver":"fixture"`, `,"method":"POST"`, ``, false},
		{"legacy", `"cloudflare":true`, ``, ``, false},
		{"both", `"solver":"fixture","cloudflare":true`, ``, ``, false},
		{"post retry after", `"solver":"fixture"`, `,"method":"POST"`, `,"read_only_post":true,"retry_after_5xx":true`, false},
		{"invalid status", `"solver":"fixture"`, ``, `,"statuses":[403]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeOperation(strings.NewReader(fmt.Sprintf(`{"request":{"url":"http://fixture.invalid",%s%s},"retry_policy":{"attempts":2,"backoff_ms":1%s}}`, tc.fields, tc.request, tc.extra)))
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
	_, err := decodeOperation(strings.NewReader(`{"mode":"browser","request":{"url":"http://fixture.invalid","solver":"fixture"},"retry_policy":{"attempts":2,"backoff_ms":1}}`))
	if err == nil {
		t.Fatal("browser solver accepted")
	}
}
