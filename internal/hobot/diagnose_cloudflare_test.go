package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiscoverCloudflareSolvesPass(t *testing.T) {
	var solverHits int
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1" || r.Method != http.MethodPost {
			http.Error(w, "unexpected", http.StatusNotFound)
			return
		}
		solverHits++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"solution": map[string]any{
				"cookies":   []map[string]string{{"name": "cf_clearance", "value": "token"}},
				"userAgent": "Solver/1",
			},
		})
	}))
	defer solver.Close()

	var donorHits int
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		donorHits++
		if r.Header.Get("Cookie") != "cf_clearance=token" || r.UserAgent() != "Solver/1" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "challenge")
			return
		}
		_, _ = io.WriteString(w, "catalog")
	}))
	defer donor.Close()

	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
	defer browser.Close()
	run := diagnosticRun{browser: browser, capture: testBrowserHeaders, fingerprints: fingerprints, solvers: []diagnosticSolver{{URL: solver.URL}}, solverPass: true, budget: 5 * time.Second}
	report := run.discover(t.Context(), donor.URL, parsedContentChecks(t, "--contains=catalog"), requestDefaults{TimeoutMS: 2000})

	if report.Method != "cloudflare" || report.StopReason != "" {
		t.Fatalf("report=%+v solverHits=%d donorHits=%d", report, solverHits, donorHits)
	}
	if report.Operation == nil || report.Operation.Request.Solver == "" {
		t.Fatalf("expected exported cloudflare Operation, got %+v", report.Operation)
	}
	if solverHits != 2 || len(report.Attempts) != 5 || report.Attempts[2].Method != "cloudflare" {
		t.Fatalf("solverHits=%d attempts=%+v", solverHits, report.Attempts)
	}
}

func TestDiscoverCloudflareRefusalKeepsLadder(t *testing.T) {
	// A valid pass does not count as solved when the source still refuses: the
	// method is a refusal and discovery still reaches browser.
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1" || r.Method != http.MethodPost {
			http.Error(w, "unexpected", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"solution": map[string]any{
				"cookies":   []map[string]string{{"name": "cf_clearance", "value": "token"}},
				"userAgent": "Solver/1",
			},
		})
	}))
	defer solver.Close()

	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Always refuse, even with a valid pass.
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "challenge")
	}))
	defer donor.Close()

	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
	defer browser.Close()
	run := diagnosticRun{capture: testBrowserHeaders, fingerprints: fingerprints, browser: browser, solvers: []diagnosticSolver{{URL: solver.URL}}, solverPass: true, budget: 5 * time.Second}
	report := run.discover(t.Context(), donor.URL, parsedContentChecks(t, "--contains=catalog"), requestDefaults{TimeoutMS: 2000})

	if report.StopReason != "no_match" {
		t.Fatalf("report=%+v", report)
	}
	if len(report.Attempts) != 5 || report.Attempts[4].Method != "browser" {
		t.Fatalf("attempts=%+v", report.Attempts)
	}
	for _, attempt := range report.Attempts[:4] {
		if attempt.Outcome != "refusal" {
			t.Fatalf("attempt=%+v, want refusal", attempt)
		}
	}
}

func TestDiscoverCloudflareTriesSolversInOrder(t *testing.T) {
	var firstHits, secondHits int
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firstHits++
		// Answers ok but with no clearance: an incomplete pass, not a solved captcha.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":   "ok",
			"solution": map[string]any{"cookies": []map[string]string{}, "userAgent": "Solver/1"},
		})
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1" || r.Method != http.MethodPost {
			http.Error(w, "unexpected", http.StatusNotFound)
			return
		}
		secondHits++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"solution": map[string]any{
				"cookies":   []map[string]string{{"name": "cf_clearance", "value": "token"}},
				"userAgent": "Solver/2",
			},
		})
	}))
	defer second.Close()
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "cf_clearance=token" || r.UserAgent() != "Solver/2" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "challenge")
			return
		}
		_, _ = io.WriteString(w, "catalog")
	}))
	defer donor.Close()

	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
	defer browser.Close()
	run := diagnosticRun{browser: browser,
		capture:      testBrowserHeaders,
		fingerprints: fingerprints,
		solvers:      []diagnosticSolver{{Name: "first", URL: first.URL}, {Name: "second", URL: second.URL}},
		solverPass:   true,
		budget:       5 * time.Second,
	}
	report := run.discover(t.Context(), donor.URL, parsedContentChecks(t, "--contains=catalog"), requestDefaults{TimeoutMS: 2000})

	if report.Method != "cloudflare" || report.StopReason != "" {
		t.Fatalf("report=%+v firstHits=%d secondHits=%d", report, firstHits, secondHits)
	}
	if report.Operation == nil || report.Operation.Request.Solver == "" {
		t.Fatalf("expected exported cloudflare Operation")
	}
	if firstHits != 2 || secondHits != 2 || len(report.Attempts) != 7 {
		t.Fatalf("firstHits=%d secondHits=%d attempts=%+v", firstHits, secondHits, report.Attempts)
	}
	if report.Attempts[2].Route != "solver:first" || report.Attempts[3].Route != "solver:second" {
		t.Fatalf("attempts=%+v", report.Attempts)
	}
}

func TestDiscoverCloudflareFromConfiguredSolver(t *testing.T) {
	browserExecutable(t)
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1" || r.Method != http.MethodPost {
			http.Error(w, "unexpected", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"solution": map[string]any{
				"cookies":   []map[string]string{{"name": "cf_clearance", "value": "token"}},
				"userAgent": "Solver/1",
			},
		})
	}))
	defer solver.Close()
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "cf_clearance=token" || r.UserAgent() != "Solver/1" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "challenge")
			return
		}
		_, _ = io.WriteString(w, "catalog")
	}))
	defer donor.Close()

	setDiagnosticConfig(t, fmt.Sprintf(`{"diagnose":{"solvers":[{"name":"primary","url":%q}]}}`, solver.URL))
	var out bytes.Buffer
	if err := diagnoseCommand([]string{"--url", donor.URL, "--contains", "catalog", "--json"}, &out, io.Discard); err != nil {
		t.Fatalf("err=%v out=%s", err, &out)
	}
	var report discoveryReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Method != "cloudflare" || report.Operation == nil || report.Operation.Request.Solver == "" {
		t.Fatalf("report=%s", &out)
	}
}

func TestDiscoverControlFixtureIgnoresConfiguredSolver(t *testing.T) {
	browserExecutable(t)
	var solverHits int
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		solverHits++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer solver.Close()
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Refuse plain so the ladder would reach the solver stage if it ran.
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "challenge")
	}))
	defer donor.Close()

	setDiagnosticConfig(t, fmt.Sprintf(`{"diagnose":{"solvers":[{"name":"primary","url":%q}]}}`, solver.URL))
	var out bytes.Buffer
	_ = diagnoseCommand([]string{"--url", donor.URL, "--control-fixture", "--json"}, &out, io.Discard)
	var report discoveryReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Method == "flaresolverr" || solverHits != 0 {
		t.Fatalf("control fixture used the configured solver without an explicit flag: method=%s solverHits=%d", report.Method, solverHits)
	}
}

func TestDiscoverExplicitEmptySolverDisablesDefault(t *testing.T) {
	browserExecutable(t)
	var solverHits int
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		solverHits++
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"solution": map[string]any{
				"cookies":   []map[string]string{{"name": "cf_clearance", "value": "token"}},
				"userAgent": "Solver/1",
			},
		})
	}))
	defer solver.Close()
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") == "cf_clearance=token" {
			_, _ = io.WriteString(w, "fixture")
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "challenge")
	}))
	defer donor.Close()

	setDiagnosticConfig(t, fmt.Sprintf(`{"diagnose":{"solvers":[{"name":"primary","url":%q}]}}`, solver.URL))
	var out bytes.Buffer
	_ = diagnoseCommand([]string{"--url", donor.URL, "--contains", "fixture", "--flare-solverr=", "--json"}, &out, io.Discard)
	var report discoveryReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Method == "cloudflare" || solverHits != 0 {
		t.Fatalf("empty --flare-solverr did not disable the configured default: method=%s solverHits=%d", report.Method, solverHits)
	}
}

func TestDiscoverCloudflareCancellationStopsSolverRetries(t *testing.T) {
	var posts atomic.Int32
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1" || r.Method != http.MethodPost {
			http.Error(w, "unexpected", http.StatusNotFound)
			return
		}
		posts.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer solver.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for posts.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()

	run := diagnosticRun{discoveryPolicy: diagnoseConfiguration{SolverAttempts: 3}}
	operation := Operation{Mode: "plain", Request: &Request{URL: "https://donor.invalid/", Cloudflare: true}}
	prepared, err := prepareOperation(operation)
	if err != nil {
		t.Fatal(err)
	}
	operation = prepared.operation
	if _, err := run.sourceFetch(ctx, operation, &diagnosticTrace{}, solver.URL, nil); err == nil {
		t.Fatal("expected cancellation error")
	}
	// A second attempt would fire after the shipped backoff only if the solve
	// were detached from the attempt context (the old cachedPass path). Wait
	// past that window and assert no further POST was sent.
	time.Sleep(700 * time.Millisecond)
	if got := posts.Load(); got != 1 {
		t.Fatalf("solver posts=%d, want 1 (cancellation must stop retries)", got)
	}
}
