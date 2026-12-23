package hobot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiscoverySolverIndependentTimeout(t *testing.T) {
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(150 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, `{"status":"ok","solution":{"cookies":[{"name":"cf_clearance","value":"pear"}],"userAgent":"Fixture/1"}}`)
	}))
	defer solver.Close()
	for _, tc := range []struct {
		name    string
		delay   time.Duration
		outcome string
	}{
		{"full response allowance", 50 * time.Millisecond, "success"},
		{"response remains bounded", 250 * time.Millisecond, "timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-time.After(tc.delay):
				case <-r.Context().Done():
					return
				}
				_, _ = io.WriteString(w, "pear")
			}))
			defer source.Close()
			_, operation := discoveryOperation("cloudflare", "", source.URL)
			operation.TimeoutMS = 100
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			report := (diagnosticRun{}).discoverStage(ctx, "cloudflare", "cloudflare", operation, nil, diagnosticSolver{URL: solver.URL})
			if len(report.Attempts) != 1 || report.Attempts[0].Outcome != tc.outcome {
				t.Fatalf("report=%+v", report)
			}
			if tc.outcome == "success" && (report.Operation == nil || report.Operation.TimeoutMS != 20100 || report.Attempts[0].Command == "") {
				t.Fatalf("replay=%+v", report)
			}
		})
	}
}

func TestDiscoverySolverParentStopsWork(t *testing.T) {
	for _, mode := range []string{"budget", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()
			solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				if mode == "cancelled" {
					cancel()
				}
				<-r.Context().Done()
			}))
			defer solver.Close()
			_, operation := discoveryOperation("cloudflare", "", "http://127.0.0.1:1/")
			operation.TimeoutMS = 10
			report := (diagnosticRun{}).discoverStage(ctx, "cloudflare", "cloudflare", operation, nil, diagnosticSolver{URL: solver.URL})
			if report.StopReason != mode {
				t.Fatalf("report=%+v", report)
			}
		})
	}
}

func TestDiscoveryOrdinaryTimeouts(t *testing.T) {
	for _, transport := range []string{"plain", "browser", "flaresolverr"} {
		t.Run(transport, func(t *testing.T) {
			if got := (diagnosticRun{}).discoveryAttemptTimeout(transport, Operation{TimeoutMS: 17}); got != 17*time.Millisecond {
				t.Fatalf("timeout=%v", got)
			}
		})
	}
}

func TestDiscoveryReplayTimeoutBoundaries(t *testing.T) {
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-time.After(150 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, `{"status":"ok","solution":{"cookies":[{"name":"cf_clearance","value":"pear"}],"userAgent":"Fixture/1"}}`)
	}))
	defer solver.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer source.Close()
	for _, timeout := range []int{100, 279999, 280000, 280001, 300000} {
		t.Run(fmt.Sprint(timeout), func(t *testing.T) {
			_, operation := discoveryOperation("cloudflare", "", source.URL)
			operation.TimeoutMS = timeout
			report := (diagnosticRun{}).discoverStage(t.Context(), "cloudflare", "cloudflare", operation, nil, diagnosticSolver{URL: solver.URL})
			if report.Operation == nil {
				t.Fatalf("report=%+v", report)
			}
			want := min(300000, timeout+20000)
			if want == timeout {
				want = 0
			}
			if report.Operation.TimeoutMS != want {
				t.Fatalf("timeout=%d", report.Operation.TimeoutMS)
			}
			if _, err := prepareOperation(*report.Operation); err != nil {
				t.Fatal(err)
			}
			payload, err := json.Marshal(report.Operation)
			if err != nil {
				t.Fatal(err)
			}
			cache := newCachedPass(newFlareSolverr(solver.URL, time.Second))
			handler := &FetchHandler{Plain: &cloudflaredFetcher{solver: cache, solvers: map[string]*cachedPass{"flag": cache}, next: &PlainFetcher{Transport: http.DefaultTransport}}, solver: cache, solvers: map[string]*cachedPass{"flag": cache}}
			result := decodeResult(t, postOperation(t, handler, string(payload)))
			if result.Status != 200 || result.Body != "pear" {
				t.Fatalf("result=%+v", result)
			}
		})
	}
}

func TestDiscoverySolverTransportTimeout(t *testing.T) {
	for _, method := range []string{"cloudflare", "cloudflare_tls"} {
		transport, operation := discoveryOperation(method, "", "https://example.test/")
		operation.TimeoutMS = 100
		if got := (diagnosticRun{}).discoveryAttemptTimeout(transport, operation); got != 20100*time.Millisecond {
			t.Errorf("%s timeout %s", method, got)
		}
	}
}

func TestDiscoverySolverCallLimit(t *testing.T) {
	var calls atomic.Int32
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var payload solverRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		if payload.MaxTimeout != 20000 {
			t.Errorf("solver timeout = %d ms", payload.MaxTimeout)
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer solver.Close()
	transport, operation := discoveryOperation("cloudflare", "", "http://127.0.0.1:1/")
	run := diagnosticRun{discoveryPolicy: shippedConfiguration().Diagnose}
	report := run.discoverStage(t.Context(), "cloudflare", transport, operation, nil, diagnosticSolver{URL: solver.URL})
	if len(report.Attempts) != 1 || report.Attempts[0].Outcome != "error" {
		t.Fatalf("report=%+v", report)
	}
	if calls.Load() != 1 {
		t.Fatalf("solver calls = %d", calls.Load())
	}
}

func TestDiscoverySolverPolicy(t *testing.T) {
	for _, tc := range []struct{ count, milliseconds int }{{0, 0}, {1, 20100}, {2, 40600}, {3, 61100}, {4, 0}} {
		c := shippedConfiguration()
		c.Diagnose.SolverAttempts = tc.count
		if err := c.validate(); (err != nil) != (tc.milliseconds == 0) {
			t.Fatalf("count %d: %v", tc.count, err)
		}
		if tc.milliseconds != 0 {
			run := diagnosticRun{discoveryPolicy: c.Diagnose}
			if got := run.discoveryAttemptTimeout("cloudflare", Operation{TimeoutMS: 100}); got != time.Duration(tc.milliseconds)*time.Millisecond {
				t.Errorf("%d: %s", tc.count, got)
			}
		}
	}
}
