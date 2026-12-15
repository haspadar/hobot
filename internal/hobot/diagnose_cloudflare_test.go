package hobot

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
		if r.Header.Get("Cookie") != "cf_clearance=token" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "challenge")
			return
		}
		_, _ = io.WriteString(w, "catalog")
	}))
	defer donor.Close()

	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	run := diagnosticRun{capture: testBrowserHeaders, fingerprints: fingerprints, solver: solver.URL, solverPass: true, budget: 5 * time.Second}
	report := run.discover(t.Context(), donor.URL, "catalog", requestDefaults{TimeoutMS: 2000})

	if report.Method != "cloudflare" || report.StopReason != "" {
		t.Fatalf("report=%+v solverHits=%d donorHits=%d", report, solverHits, donorHits)
	}
	if report.Operation == nil || !report.Operation.Request.Cloudflare {
		t.Fatalf("expected exported cloudflare Operation, got %+v", report.Operation)
	}
	if solverHits != 1 || len(report.Attempts) != 3 || report.Attempts[2].Method != "cloudflare" {
		t.Fatalf("solverHits=%d attempts=%+v", solverHits, report.Attempts)
	}
}

func TestDiscoverCloudflareRefusalKeepsLadder(t *testing.T) {
	// A solver that returns an incomplete pass must not count as solved: the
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
	run := diagnosticRun{capture: testBrowserHeaders, fingerprints: fingerprints, browser: browser, solver: solver.URL, solverPass: true, budget: 5 * time.Second}
	report := run.discover(t.Context(), donor.URL, "catalog", requestDefaults{TimeoutMS: 2000})

	if report.StopReason != "no_match" {
		t.Fatalf("report=%+v", report)
	}
	if len(report.Attempts) != 4 || report.Attempts[3].Method != "browser" {
		t.Fatalf("attempts=%+v", report.Attempts)
	}
	for _, attempt := range report.Attempts[:3] {
		if attempt.Outcome != "refusal" {
			t.Fatalf("attempt=%+v, want refusal", attempt)
		}
	}
}
