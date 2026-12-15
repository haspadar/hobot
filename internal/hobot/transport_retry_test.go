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

func TestTransportTerminalHeaderPresence(t *testing.T) {
	for _, policy := range []bool{false, true} {
		for _, name := range []string{"Cf-Mitigated", "Retry-After"} {
			for _, values := range [][]string{{""}, {"", "5"}, {"5"}} {
				t.Run(fmt.Sprintf("%v/%s/%v", policy, name, values), func(t *testing.T) {
					var calls atomic.Int32
					upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
						calls.Add(1)
						for _, v := range values {
							w.Header().Add(name, v)
						}
						w.WriteHeader(503)
						_, _ = io.WriteString(w, "refusal")
					}))
					defer upstream.Close()
					extra := ""
					if policy {
						extra = `,"retry_policy":{"attempts":2,"backoff_ms":1}`
					}
					response := postOperation(t, &FetchHandler{Plain: retryFetcher{next: &PlainFetcher{}}}, fmt.Sprintf(`{"request":{"url":%q}%s}`, upstream.URL, extra))
					if calls.Load() != 1 || response.Code != 200 {
						t.Fatalf("calls=%d HTTP=%d body=%s", calls.Load(), response.Code, response.Body)
					}
					if result := decodeResult(t, response); result.Status != 503 || result.Body != "refusal" {
						t.Fatalf("result=%+v", result)
					}
				})
			}
		}
	}
}

func TestTransportRefusalBodyTimeoutPolicies(t *testing.T) {
	for _, policy := range []bool{false, true} {
		t.Run(fmt.Sprint(policy), func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(403)
				_ = http.NewResponseController(w).Flush()
				<-r.Context().Done()
			}))
			defer upstream.Close()
			extra := ""
			want := int32(2)
			if policy {
				extra = `,"retry_policy":{"attempts":2,"backoff_ms":1}`
				want = 1
			}
			r := postOperation(t, &FetchHandler{Plain: retryFetcher{next: &PlainFetcher{}}}, fmt.Sprintf(`{"request":{"url":%q},"idle_timeout_ms":20%s}`, upstream.URL, extra))
			if calls.Load() != want || r.Code != 504 {
				t.Fatalf("calls=%d want=%d HTTP=%d body=%s", calls.Load(), want, r.Code, r.Body)
			}
		})
	}
}

func TestTransportHeaderPresenceWithoutValues(t *testing.T) {
	for _, status := range []int{429, 503} {
		p := RetryPolicy{Attempts: 2, BackoffMS: 1, MaxBackoffMS: 1, Statuses: []int{status}, RetryAfter5xx: true}
		result := Result{Status: status, Headers: http.Header{"Retry-After": nil}}
		if _, allowed := policyDelay(p, result, 0, time.Now()); allowed {
			t.Fatalf("HTTP %d accepted Retry-After with no values", status)
		}
	}
}
