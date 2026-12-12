package hobot

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHostCircuitLoopbackBaseline(t *testing.T) {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/forbidden" {
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(503)
	}))
	defer target.Close()
	policy := &hostPolicy{hosts: make(map[string]*hostState)}
	handler := &FetchHandler{Plain: hostLimitedFetcher{policy: policy, next: retryFetcher{next: &PlainFetcher{}}}}
	for i := 1; i <= 4; i++ {
		path := "/temporary"
		if i == 4 {
			path = "/forbidden"
		}
		response := postOperation(t, handler, fmt.Sprintf(`{"retry":false,"request":{"url":%q}}`, target.URL+path))
		var result Result
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		t.Logf("operation=%d API=%d upstream=%d fixture_calls=%d body=%s", i, response.Code, result.Status, calls.Load(), response.Body.String())
		if i <= 3 && (response.Code != http.StatusOK || result.Status != 503) {
			t.Fatalf("temporary operation %d lost upstream result", i)
		}
		if i == 4 && (response.Code != 503 || calls.Load() != 3) {
			t.Fatal("default guard did not block fourth request")
		}
	}
}

func TestConfiguredHostCircuitLoopback(t *testing.T) {
	for _, tc := range []struct {
		name      string
		statuses  []int
		attempts  int
		wantAPI   []int
		wantCalls int32
	}{
		{"five final failures", []int{503, 503, 503, 503, 503, 403}, 1, []int{200, 200, 200, 200, 200, 503}, 5},
		{"ordinary refusal resets", []int{503, 503, 503, 403, 503, 503, 503, 503, 403}, 1, []int{200, 200, 200, 200, 200, 200, 200, 200, 200}, 9},
		{"retries count once", []int{503, 503, 503, 503, 503, 403}, 3, []int{200, 200, 200, 200, 200, 503}, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				code, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
				if err != nil {
					t.Error(err)
					code = 500
				}
				w.WriteHeader(code)
			}))
			defer target.Close()
			config, err := parsedServeConfig(t, "--config", configFile(t, `{"serve":{"host_failure_threshold":5,"host_failure_cooldown":"30s"}}`))
			if err != nil {
				t.Fatal(err)
			}
			policy := &hostPolicy{hosts: make(map[string]*hostState), circuit: config.Serve.hostCircuit()}
			handler := &FetchHandler{Plain: hostLimitedFetcher{policy: policy, next: retryFetcher{next: &PlainFetcher{}}}}
			for i, status := range tc.statuses {
				payload := fmt.Sprintf(`{"retry_policy":{"attempts":%d,"backoff_ms":1},"request":{"url":%q}}`, tc.attempts, fmt.Sprintf("%s/%d", target.URL, status))
				response := postOperation(t, handler, payload)
				var result Result
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if response.Code != tc.wantAPI[i] || (response.Code == 200 && result.Status != status) {
					t.Fatalf("operation=%d API=%d upstream=%d body=%s", i+1, response.Code, result.Status, response.Body.String())
				}
			}
			if calls.Load() != tc.wantCalls {
				t.Fatalf("fixture calls=%d want=%d", calls.Load(), tc.wantCalls)
			}
		})
	}
}

func TestHostCircuitConfigurationBoundsAndPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name, override string
		flags          []string
		threshold      int
		cooldown       time.Duration
		invalid        bool
	}{
		{name: "default", override: `{}`, threshold: 3, cooldown: 30 * time.Second},
		{name: "file", override: `{"serve":{"host_failure_threshold":5,"host_failure_cooldown":"2m"}}`, threshold: 5, cooldown: 2 * time.Minute},
		{name: "flags", override: `{"serve":{"host_failure_threshold":5,"host_failure_cooldown":"2m"}}`, flags: []string{"--host-failure-threshold=7", "--host-failure-cooldown=1s"}, threshold: 7, cooldown: time.Second},
		{name: "lower bounds", override: `{"serve":{"host_failure_threshold":1,"host_failure_cooldown":"1ms"}}`, threshold: 1, cooldown: time.Millisecond},
		{name: "upper bounds", override: `{"serve":{"host_failure_threshold":100,"host_failure_cooldown":"30m"}}`, threshold: 100, cooldown: 30 * time.Minute},
		{name: "disabled threshold", override: `{"serve":{"host_failure_threshold":0}}`, invalid: true},
		{name: "negative threshold", override: `{"serve":{"host_failure_threshold":-1}}`, invalid: true},
		{name: "large threshold", override: `{"serve":{"host_failure_threshold":101}}`, invalid: true},
		{name: "fractional threshold", override: `{"serve":{"host_failure_threshold":1.5}}`, invalid: true},
		{name: "null threshold", override: `{"serve":{"host_failure_threshold":null}}`, invalid: true},
		{name: "disabled cooldown", override: `{"serve":{"host_failure_cooldown":"0s"}}`, invalid: true},
		{name: "negative cooldown", override: `{"serve":{"host_failure_cooldown":"-1s"}}`, invalid: true},
		{name: "short cooldown", override: `{"serve":{"host_failure_cooldown":"999us"}}`, invalid: true},
		{name: "large cooldown", override: `{"serve":{"host_failure_cooldown":"30m1ms"}}`, invalid: true},
		{name: "numeric cooldown", override: `{"serve":{"host_failure_cooldown":30}}`, invalid: true},
		{name: "null cooldown", override: `{"serve":{"host_failure_cooldown":null}}`, invalid: true},
		{name: "invalid flag", override: `{}`, flags: []string{"--host-failure-threshold=0"}, invalid: true},
		{name: "invalid duration flag", override: `{}`, flags: []string{"--host-failure-cooldown=0s"}, invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"--config", configFile(t, tc.override)}, tc.flags...)
			config, err := parsedServeConfig(t, args...)
			if tc.invalid {
				if err == nil {
					t.Fatal("invalid guard accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := config.Serve.hostCircuit(); got.threshold != tc.threshold || got.cooldown != tc.cooldown {
				t.Fatalf("effective guard=%+v", got)
			}
		})
	}
}

func TestConfiguredHostCircuitExpiryAndProbe(t *testing.T) {
	config := hostCircuitConfig{threshold: 5, cooldown: 2 * time.Minute}
	start := time.Now()
	var breaker hostBreaker
	for i := range 5 {
		breaker.record(upstreamFailed, start.Add(time.Duration(i)*time.Second), config)
	}
	if want := start.Add(4*time.Second + config.cooldown); !breaker.openUntil.Equal(want) {
		t.Fatalf("openUntil=%v want=%v", breaker.openUntil, want)
	}
	policy := &hostPolicy{hosts: map[string]*hostState{"fixture.invalid": {breakers: map[string]*hostBreaker{"west": &breaker}}}, circuit: config}
	hosts := map[string]struct{}{"fixture.invalid": {}}
	if _, err := policy.acquire(hosts, "west", breaker.openUntil.Add(-time.Nanosecond)); !errors.Is(err, errCircuitOpen) {
		t.Fatalf("before cooldown=%v", err)
	}
	probe, err := policy.acquire(hosts, "west", breaker.openUntil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := policy.acquire(hosts, "west", breaker.openUntil); !errors.Is(err, errCircuitOpen) {
		t.Fatalf("second probe=%v", err)
	}
	// The selected route remains isolated while host capacity is still shared.
	other, err := policy.acquire(hosts, "east", start)
	if err != nil {
		t.Fatal(err)
	}
	other.release(noOutcome, nil)
	probe.release(upstreamAnswered, nil)
	if state := policy.hosts["fixture.invalid"]; state != nil && state.breakers["west"] != nil {
		t.Fatal("successful probe did not reset circuit")
	}
}

func TestConfiguredHostCircuitStreakExpiry(t *testing.T) {
	config := hostCircuitConfig{threshold: 5, cooldown: 2 * time.Minute}
	start := time.Now()
	for _, tc := range []struct {
		name string
		gap  time.Duration
		want int
	}{
		{"within configured window", time.Minute, 2},
		{"at configured boundary", 2 * time.Minute, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var breaker hostBreaker
			breaker.record(upstreamFailed, start, config)
			breaker.record(upstreamFailed, start.Add(tc.gap), config)
			if breaker.failures != tc.want {
				t.Fatalf("streak=%d want=%d", breaker.failures, tc.want)
			}
		})
	}
}

func TestConfiguredHostCircuitFailedProbeReopens(t *testing.T) {
	config := hostCircuitConfig{threshold: 5, cooldown: 2 * time.Minute}
	start := time.Now()
	breaker := hostBreaker{failures: 5, lastFailed: start, probing: true, generation: 1}
	breaker.record(upstreamFailed, start.Add(3*time.Minute), config)
	if breaker.generation != 2 || !breaker.openUntil.Equal(start.Add(5*time.Minute)) {
		t.Fatalf("probe failed to reopen: %+v", breaker)
	}
}

func TestConfiguredHostCircuitPrunesAfterConfiguredWindow(t *testing.T) {
	config := hostCircuitConfig{threshold: 5, cooldown: 2 * time.Minute}
	start := time.Now()
	policy := &hostPolicy{hosts: map[string]*hostState{"fixture.invalid": {breakers: map[string]*hostBreaker{"west": {failures: 1, lastFailed: start}}}}, circuit: config}
	policy.prune(start.Add(time.Minute), maxTrackedHosts)
	if len(policy.hosts) != 1 {
		t.Fatal("state pruned before configured window")
	}
	policy.prune(start.Add(2*time.Minute), maxTrackedHosts)
	if len(policy.hosts) != 0 {
		t.Fatal("idle state retained after configured window")
	}
}
