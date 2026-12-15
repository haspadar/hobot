package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiscoveryAttemptOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		status           int
		err              error
	}{
		{name: "success", body: "catalog", status: 200, want: "success"},
		{name: "empty 200", status: 200, want: "empty_body"},
		{name: "status", status: 500, body: "failure", want: "source_status"},
		{name: "redirect", status: 302, body: "moved", want: "source_status"},
		{name: "not found", status: 404, body: "missing", want: "source_status"},
		{name: "rate limited", status: 429, body: "wait", want: "source_status"},
		{name: "unauthorized", status: 401, body: "denied", want: "refusal"},
		{name: "script challenge", status: 200, body: "_cf_chl_opt", want: "refusal"},
		{name: "attention challenge", status: 200, body: "Attention Required", want: "refusal"},
		{name: "error", err: errors.New("http://secret.invalid/?key=private"), want: "error"},
		{name: "deadline", err: context.DeadlineExceeded, want: "timeout"},
		{name: "idle", err: errUpstreamIdleTimeout, want: "timeout"},
		{name: "cancelled", err: context.Canceled, want: "cancelled"},
		{name: "refused", status: 403, err: context.DeadlineExceeded, want: "refusal"},
		{name: "challenge", body: "Just a moment", status: 200, want: "refusal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := discoveryOutcome(Result{Status: tc.status, Body: tc.body}, tc.err, t.Context()); got != tc.want {
				t.Fatalf("outcome=%s, want %s", got, tc.want)
			}
		})
	}
}

func TestDiscoverPlainStillOpensBrowser(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "browser-started")
	executable := filepath.Join(t.TempDir(), "browser-spy")
	t.Setenv("HOBOT_DISCOVERY_MARKER", marker)
	if err := os.WriteFile(executable, []byte("#!/bin/sh\ntouch \"$HOBOT_DISCOVERY_MARKER\"\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	browser := newDiagnosticBrowserFetcher(executable)
	defer browser.Close()
	var hits atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, "catalog")
	}))
	defer donor.Close()
	pool := newFingerprintPool()
	defer pool.close()
	run := diagnosticRun{fingerprints: pool, capture: testBrowserHeaders, browser: browser, budget: time.Second}
	report := run.discover(t.Context(), donor.URL, parsedContentChecks(t, "--contains=catalog"), requestDefaults{TimeoutMS: 1000})
	if report.Method != "plain" || report.StopReason != "" || hits.Load() != 2 || len(report.Attempts) != 3 || report.Attempts[2].Method != "browser" {
		t.Fatalf("report=%+v requests=%d", report, hits.Load())
	}

	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("browser launch marker: %v", err)
	}
}

func TestDiscoverRetainsAttemptsBeforeWinner(t *testing.T) {
	var hits atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) > 1 {
			_, _ = io.WriteString(w, "catalog")
		}
	}))
	defer donor.Close()
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
	defer browser.Close()
	run := diagnosticRun{browser: browser, capture: testBrowserHeaders, fingerprints: fingerprints, budget: time.Second}
	report := run.discover(t.Context(), donor.URL, parsedContentChecks(t, "--contains=catalog"), requestDefaults{TimeoutMS: 1000})
	if report.Method != "tls_fingerprint" || report.Operation == nil || len(report.Attempts) != 3 || report.Attempts[0].Outcome != "empty_body" || report.Attempts[1].Outcome != "success" || report.Attempts[2].Method != "browser" {
		t.Fatalf("report=%+v", report)
	}
}

func TestDiscoverCancellationPreservesStartedAttempt(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var hits atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		cancel()
		<-r.Context().Done()
	}))
	defer donor.Close()
	report := (diagnosticRun{capture: testBrowserHeaders, budget: time.Second}).discover(ctx, donor.URL, nil, requestDefaults{TimeoutMS: 1000})
	if report.StopReason != "cancelled" || hits.Load() != 1 || len(report.Attempts) != 1 || report.Attempts[0].Outcome != "cancelled" {
		t.Fatalf("report=%+v requests=%d", report, hits.Load())
	}
}

func TestDiscoverPrecancelledHasNoAttempts(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	report := (diagnosticRun{capture: testBrowserHeaders, budget: time.Second}).discover(ctx, "http://unused.invalid/", nil, requestDefaults{})
	if report.StopReason != "cancelled" || len(report.Attempts) != 0 {
		t.Fatalf("report=%+v", report)
	}
}

func TestDiscoveryReportExplainsOutcomesAndStop(t *testing.T) {
	report := discoveryReport{Attempts: []discoveryAttempt{
		{Method: "plain", Route: "direct", SourceStatus: 200, Outcome: "empty_body"},
		{Method: "tls_fingerprint", Route: "direct", SourceStatus: 200, Outcome: "content_mismatch"},
	}, StopReason: "budget"}
	var text bytes.Buffer
	if err := writeDiscoveryReport(&text, report, false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1. plain | direct | source=200 | empty response", "2. tls_fingerprint", "content did not match", "total time budget exhausted (budget)"} {
		if !strings.Contains(text.String(), want) {
			t.Fatalf("missing %q: %s", want, &text)
		}
	}
	var data bytes.Buffer
	if err := writeDiscoveryReport(&data, report, true); err != nil {
		t.Fatal(err)
	}
	var got discoveryReport
	if err := json.Unmarshal(data.Bytes(), &got); err != nil || !reflect.DeepEqual(got, report) {
		t.Fatalf("report=%s error=%v", &data, err)
	}
}

func TestDiscoverErrorDoesNotDiscloseTarget(t *testing.T) {
	// Close a loopback listener to obtain a deterministic connection failure.
	donor := httptest.NewServer(http.NotFoundHandler())
	donor.Close()
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
	defer browser.Close()
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	run := diagnosticRun{capture: testBrowserHeaders, budget: time.Second, browser: browser, fingerprints: fingerprints}
	report := run.discover(t.Context(), donor.URL+"/private-path?q=private-query#private-fragment", parsedContentChecks(t, "--contains=private-content"), requestDefaults{TimeoutMS: 1000})
	for _, asJSON := range []bool{false, true} {
		var out bytes.Buffer
		if err := writeDiscoveryReport(&out, report, asJSON); err != nil {
			t.Fatal(err)
		}
		for _, hidden := range []string{donor.URL, "private-path", "private-query", "private-fragment", "private-content", "connection refused"} {
			if strings.Contains(out.String(), hidden) {
				t.Fatalf("report disclosed %q: %s", hidden, &out)
			}
		}
	}
	if len(report.Attempts) != 3 || report.StopReason != "no_match" || report.Attempts[0].Outcome != "error" {
		t.Fatalf("report=%+v", report)
	}
}

func testBrowserHeaders(context.Context, string) (map[string]string, error) {
	return map[string]string{"User-Agent": "Fixture/1", "Accept": "text/html"}, nil
}

func TestDiscoverHeaderCaptureFailureIsReported(t *testing.T) {
	for _, ua := range []string{"", "Go-http-client/1.1", "Mozilla/5.0 HeadlessChrome/100"} {
		t.Run(ua, func(t *testing.T) {
			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
			defer server.Close()
			run := diagnosticRun{budget: time.Second, capture: func(context.Context, string) (map[string]string, error) {
				return map[string]string{"User-Agent": ua}, nil
			}}
			report := run.discover(t.Context(), server.URL, nil, requestDefaults{TimeoutMS: 1000})
			if report.StopReason != "headers_unavailable" || len(report.Attempts) != 0 || hits.Load() != 0 {
				t.Fatalf("report=%+v hits=%d", report, hits.Load())
			}
		})
	}
}
