package hobot

import (
	"bytes"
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
	"testing/synctest"
	"time"
)

func TestPlainDelayValidation(t *testing.T) {
	for _, tc := range []struct {
		fields string
		valid  bool
	}{
		{``, true}, {`"delay_before_ms":0,`, true}, {`"delay_before_ms":1,`, true}, {`"delay_before_ms":800,`, true}, {`"delay_before_ms":4000,`, true}, {`"delay_before_ms":30000,`, true},
		{`"delay_before_ms":-1,`, false}, {`"delay_before_ms":30001,`, false}, {`"delay_before_ms":null,`, false},
		{`"delay_before_ms":true,`, false}, {`"delay_before_ms":"4",`, false}, {`"delay_before_ms":1.5,`, false},
		{`"delay_before_ms":1,"DELAY_BEFORE_MS":2,`, false},
		{`"mode":"browser","delay_before_ms":1,`, false}, {`"mode":"browser","delay_before_ms":0,`, true},
	} {
		t.Run(tc.fields, func(t *testing.T) {
			_, err := decodeOperation(strings.NewReader(`{` + tc.fields + `"request":{"url":"http://local.invalid"}}`))
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
}

type delayTransport struct {
	calls    []time.Time
	statuses []int
}

func (f *delayTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls = append(f.calls, time.Now())
	status := 200
	if len(f.statuses) >= len(f.calls) {
		status = f.statuses[len(f.calls)-1]
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("local")), Request: req}, nil
}

func TestPlainDelayChainAndFirstOperation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := &delayTransport{}
		fetcher := &PlainFetcher{Transport: transport}
		start := time.Now()
		op := Operation{DelayBeforeMS: 4000, Requests: []Request{{Method: "GET", URL: "http://local.invalid/a"}, {Method: "GET", URL: "http://local.invalid/b"}}}
		if _, err := fetcher.Fetch(t.Context(), op); err != nil {
			t.Fatal(err)
		}
		if len(transport.calls) != 2 || transport.calls[0].Sub(start) != 4*time.Second || !transport.calls[1].Equal(transport.calls[0]) {
			t.Fatalf("chain times=%v", transport.calls)
		}
		if op.DelayBeforeMS != 4000 {
			t.Fatal("caller operation mutated")
		}
	})
}

func TestPlainDelayPaidOnceOutsideAttempts(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprint(explicit), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				transport := &delayTransport{statuses: []int{503, 200}}
				op := Operation{Mode: "plain", DelayBeforeMS: 4000, Requests: []Request{{Method: "GET", URL: "http://local.invalid"}}}
				backoff := retryDelay
				if explicit {
					op.RetryPolicy = &RetryPolicy{Attempts: 2, BackoffMS: 10, MaxBackoffMS: 10, Statuses: []int{503}}
					op.AttemptTimeoutMS = 100
					backoff = 10 * time.Millisecond
				}
				start := time.Now()
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				result, err := (retryFetcher{next: &PlainFetcher{Transport: transport}}).Fetch(ctx, op)
				if err != nil || result.Status != 200 || len(transport.calls) != 2 {
					t.Fatalf("result=%+v calls=%d error=%v", result, len(transport.calls), err)
				}
				if transport.calls[0].Sub(start) != 4*time.Second || transport.calls[1].Sub(transport.calls[0]) != backoff {
					t.Fatalf("attempt times=%v", transport.calls)
				}
			})
		})
	}
}

func TestPlainDelayCancellationAndOverallBudget(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelled), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				transport := &delayTransport{}
				policy := &hostPolicy{hosts: make(map[string]*hostState), concurrency: 1}
				handler := &FetchHandler{Plain: hostLimitedFetcher{policy: policy, next: retryFetcher{next: &PlainFetcher{Transport: transport}}}}
				request := httptest.NewRequest("POST", "/fetch", strings.NewReader(`{"delay_before_ms":4000,"timeout_ms":100,"request":{"url":"http://local.invalid"}}`))
				request.Header.Set("Content-Type", "application/json")
				ctx, cancel := context.WithCancel(request.Context())
				defer cancel()
				if cancelled {
					time.AfterFunc(50*time.Millisecond, cancel)
				}
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request.WithContext(ctx))
				want := 504
				if cancelled {
					want = 502
				}
				if response.Code != want || len(transport.calls) != 0 || len(policy.hosts) != 0 {
					t.Fatalf("HTTP=%d calls=%d hosts=%d body=%s", response.Code, len(transport.calls), len(policy.hosts), response.Body.String())
				}
			})
		})
	}
}

func TestPlainDelayDoesNotReserveSharedHost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := &delayTransport{}
		policy := &hostPolicy{hosts: make(map[string]*hostState), concurrency: 1}
		fetcher := hostLimitedFetcher{policy: policy, next: retryFetcher{next: &PlainFetcher{Transport: transport}}}
		op := Operation{Mode: "plain", DelayBeforeMS: 4000, Requests: []Request{{Method: "GET", URL: "http://local.invalid"}}}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 2)
		for range 2 {
			go func() { _, err := fetcher.Fetch(ctx, op); done <- err }()
		}
		synctest.Wait()
		if len(policy.hosts) != 0 {
			t.Fatal("waiting operations reserved host state")
		}
		neighbour := op
		neighbour.DelayBeforeMS = 0
		if _, err := fetcher.Fetch(t.Context(), neighbour); err != nil {
			t.Fatal(err)
		}
		cancel()
		for range 2 {
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("cancel=%v", err)
			}
		}
		if len(transport.calls) != 1 {
			t.Fatalf("calls=%d", len(transport.calls))
		}
	})
}

func TestPlainDelayHTTPRoundTripAndDefault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, delay := range []int{0, 4000} {
			transport := &delayTransport{}
			handler := &FetchHandler{Plain: &PlainFetcher{Transport: transport}}
			start := time.Now()
			response := postOperation(t, handler, fmt.Sprintf(`{"delay_before_ms":%d,"request":{"url":"http://local.invalid"}}`, delay))
			var result Result
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != 200 || result.Status != 200 || result.Body != "local" || len(transport.calls) != 1 || transport.calls[0].Sub(start) != time.Duration(delay)*time.Millisecond {
				t.Fatalf("HTTP=%d result=%+v times=%v", response.Code, result, transport.calls)
			}
		}
	})
}

func TestFetchCommandDelayAndBudget(t *testing.T) {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); _, _ = io.WriteString(w, "local") }))
	defer target.Close()
	for _, tc := range []struct {
		delay, timeout string
		valid          bool
	}{{"0", "1000", true}, {"20", "1000", true}, {"30000", "5", false}, {"-1", "1000", false}, {"30001", "1000", false}} {
		t.Run(tc.delay+"/"+tc.timeout, func(t *testing.T) {
			before := calls.Load()
			start := time.Now()
			var out bytes.Buffer
			err := fetchCommand([]string{"--delay-before-ms=" + tc.delay, "--timeout-ms=" + tc.timeout, target.URL}, &out)
			if tc.valid {
				if err != nil || out.String() != "local" || calls.Load() != before+1 {
					t.Fatalf("output=%q error=%v", out.String(), err)
				}
				if tc.delay == "20" && time.Since(start) < 20*time.Millisecond {
					t.Fatal("CLI did not wait")
				}
			} else if err == nil || calls.Load() != before {
				t.Fatalf("error=%v calls=%d", err, calls.Load()-before)
			}
		})
	}
}

// The observer is channel-backed so concurrent completion is race-free.
type delayObserver struct{ arrivals chan time.Time }

func (f delayObserver) Fetch(_ context.Context, o Operation) (Result, error) {
	if o.DelayBeforeMS != 0 {
		return Result{}, fmt.Errorf("unconsumed delay %d", o.DelayBeforeMS)
	}
	f.arrivals <- time.Now()
	return Result{Status: 200}, nil
}
func TestPlainDelayConcurrentOperationsWaitIndependently(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		arrivals := make(chan time.Time, 2)
		done := make(chan error, 2)
		start := time.Now()
		fetcher := retryFetcher{next: delayObserver{arrivals: arrivals}}
		for range 2 {
			go func() {
				_, err := fetcher.Fetch(t.Context(), Operation{Mode: "plain", DelayBeforeMS: 800})
				done <- err
			}()
		}
		for range 2 {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
		for range 2 {
			if at := <-arrivals; at.Sub(start) != 800*time.Millisecond {
				t.Fatalf("arrival=%s", at.Sub(start))
			}
		}
	})
}
func TestPlainDelayOverallPolicyBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := &delayTransport{}
		handler := &FetchHandler{Plain: retryFetcher{next: &PlainFetcher{Transport: transport}}}
		response := postOperation(t, handler, `{"delay_before_ms":4000,"overall_timeout_ms":800,"attempt_timeout_ms":100,"retry_policy":{"attempts":1,"backoff_ms":1},"request":{"url":"http://local.invalid"}}`)
		if response.Code != 504 || len(transport.calls) != 0 {
			t.Fatalf("HTTP=%d calls=%d", response.Code, len(transport.calls))
		}
	})
}

func TestPlainDelayDiagnoseRejectsSolverReference(t *testing.T) {
	var op Operation
	if err := json.Unmarshal([]byte(`{"delay_before_ms":800,"request":{"url":"http://local.invalid"}}`), &op); err != nil {
		t.Fatal(err)
	}
	routes, _ := proxyConfig{}.routes()
	plan := diagnosticPlan{Cases: []diagnosticCase{{Name: "local", Transport: "flaresolverr", Operation: op, Check: diagnosticCheck{Status: 200, Contains: "proof"}}}}
	if _, err := plan.prepare(routes); err == nil {
		t.Fatal("solver reference silently ignored delay")
	}
}
