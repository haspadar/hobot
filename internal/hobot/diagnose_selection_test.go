package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDiagnoseSelectionCommand(t *testing.T) {
	for _, test := range []struct {
		name      string
		status    int
		body      string
		selected  string
		extra     []string
		existing  bool
		wantError bool
		wantStop  string
		wantCases int
	}{
		{name: "selected pass", body: "other", selected: "chosen", wantCases: 2},
		{name: "full plan mismatch", body: "other", wantError: true, wantCases: 2},
		{name: "selected mismatch", body: "other", selected: "comparison", wantError: true, wantCases: 2},
		{name: "missing selection", body: "other", selected: "missing", wantError: true, wantCases: 2},
		{name: "existing output", body: "other", selected: "chosen", existing: true, wantError: true, wantCases: 2},
		{name: "attempt limit", body: "other", selected: "chosen", extra: []string{"--max-attempts", "1"}, wantError: true, wantStop: "attempt_limit", wantCases: 1},
		{name: "unauthorized", status: 401, body: "other", selected: "chosen", wantError: true, wantStop: "refusal", wantCases: 2},
		{name: "forbidden", status: 403, body: "other", selected: "chosen", wantError: true, wantStop: "refusal", wantCases: 2},
		{name: "challenge", body: "_cf_chl_opt", selected: "chosen", wantError: true, wantStop: "refusal", wantCases: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Accept") == "text/plain" {
					if test.status != 0 {
						w.WriteHeader(test.status)
					}
					_, _ = io.WriteString(w, test.body)
					return
				}
				_, _ = io.WriteString(w, "ready")
			}))
			defer target.Close()
			data := fmt.Sprintf(`{"cases":[{"name":"chosen","transport":"plain","operation":{"request":{"url":%q}},"check":{"status":200,"contains":"ready"}},{"name":"comparison","transport":"plain","operation":{"request":{"url":%q,"headers":{"Accept":"text/plain"}}},"check":{"status":200,"contains":"ready"}}]}`, target.URL, target.URL)
			dir := t.TempDir()
			plan := filepath.Join(dir, "plan.json")
			output := filepath.Join(dir, "operation.json")
			if err := os.WriteFile(plan, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if test.existing {
				if err := os.WriteFile(output, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			args := append([]string{"--plan", plan, "--json"}, test.extra...)
			if test.selected != "" {
				args = append(args, "--select", test.selected, "--output", output)
			}
			var stdout, stderr bytes.Buffer
			err := diagnoseCommand(args, &stdout, &stderr)
			if (err != nil) != test.wantError {
				t.Fatalf("error=%v report=%s", err, &stdout)
			}
			var report diagnosticReport
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if len(report.Cases) != test.wantCases || report.StopReason != test.wantStop {
				t.Fatalf("%+v", report)
			}
			if test.existing {
				content, err := os.ReadFile(output)
				if err != nil || string(content) != "original" {
					t.Fatalf("output=%q error=%v", content, err)
				}
			} else if test.wantError || test.selected == "" {
				if _, err := os.Stat(output); !os.IsNotExist(err) {
					t.Fatalf("неожиданный файл: %v", err)
				}
			} else {
				info, err := os.Stat(output)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != 0600 {
					t.Fatalf("mode=%v", info.Mode())
				}
			}
		})
	}
}

func TestDiagnoseSelectedBrowserAfterPlainMismatch(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<!doctype html><main id="ready"></main><script>document.querySelector('#ready').textContent=['rendered','fixture'].join(' ')</script>`)
	}))
	defer target.Close()
	data := fmt.Sprintf(`{"cases":[{"name":"plain","transport":"plain","operation":{"request":{"url":%q}},"check":{"status":200,"contains":"rendered fixture"}},{"name":"browser","transport":"browser","operation":{"mode":"browser","timeout_ms":30000,"request":{"url":%q},"result":{"type":"text","selector":"#ready"}},"check":{"status":200,"contains":"rendered fixture"}}]}`, target.URL, target.URL)
	// Use the same explicitly resolved Chromium as the other browser fixtures;
	// CLI executable auto-detection is independent of selection outcomes.
	cases := diagnosticCases(t, data, proxyRoutes{})
	run := diagnosticTestRun(t, proxyRoutes{})
	run.browser = diagnosticWarmBrowser(t)
	report := run.execute(context.Background(), cases)
	if err := diagnosticOutcome(report, true); err != nil {
		t.Fatalf("%v: %+v", err, report)
	}
	output := filepath.Join(t.TempDir(), "operation.json")
	if err := exportDiagnostic(cases, report, "browser", output); err != nil {
		t.Fatal(err)
	}
	if len(report.Cases) != 2 {
		t.Fatalf("%+v", report)
	}
	if report.Cases[0].SourceStatus != 200 || report.Cases[0].CheckStatus != "fail" || report.Cases[1].SourceStatus != 200 || report.Cases[1].CheckStatus != "pass" {
		t.Fatalf("%+v", report)
	}
	payload, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	operation, err := decodeOperation(bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	if operation.Mode != "browser" || operation.Result.Selector != "#ready" {
		t.Fatalf("%s", payload)
	}
	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode=%v", info.Mode())
	}
}

func TestDiagnoseSelectionDoesNotHideClientFailure(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer target.Close()
	cases := diagnosticCases(t, `{"cases":[{"name":"silent","transport":"plain","operation":{"timeout_ms":10,"request":{"url":"`+target.URL+`"}},"check":{"status":200,"contains":"ready"}}]}`, proxyRoutes{})
	report := diagnosticTestRun(t, proxyRoutes{}).execute(context.Background(), cases)
	if diagnosticOutcome(report, true) == nil {
		t.Fatalf("%+v", report)
	}
}

func TestDiagnoseContextStopOnFinalCase(t *testing.T) {
	for _, test := range []struct {
		name      string
		cancelled bool
		reason    string
	}{{"cancelled", true, "cancelled"}, {"budget", false, "budget"}} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				if test.cancelled {
					cancel()
				}
				<-r.Context().Done()
			}))
			defer target.Close()
			cases := diagnosticCases(t, `{"cases":[{"name":"silent","transport":"plain","operation":{"request":{"url":"`+target.URL+`"}},"check":{"status":200,"contains":"ready"}}]}`, proxyRoutes{})
			run := diagnosticTestRun(t, proxyRoutes{})
			if !test.cancelled {
				run.budget = 20 * time.Millisecond
			}
			report := run.execute(ctx, cases)
			if report.StopReason != test.reason || diagnosticOutcome(report, true) == nil {
				t.Fatalf("%+v", report)
			}
		})
	}
}

func TestDiagnoseSelectionOutcome(t *testing.T) {
	for _, reason := range []string{"refusal", "cancelled", "budget", "attempt_limit"} {
		t.Run(reason, func(t *testing.T) {
			report := diagnosticReport{StopReason: reason, Cases: []diagnosticResult{{Name: "chosen", ClientStatus: "ok", CheckStatus: "pass"}}}
			if err := diagnosticOutcome(report, true); err == nil || !strings.Contains(err.Error(), reason) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}
