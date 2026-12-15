package hobot

import (
	"bytes"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func parsedContentChecks(t *testing.T, args ...string) discoveryContentChecks {
	t.Helper()
	flags := flag.NewFlagSet("test", flag.ContinueOnError)
	checks := addDiscoveryContentFlags(flags)
	if err := flags.Parse(args); err != nil {
		t.Fatal(err)
	}
	if err := checks.validate(); err != nil {
		t.Fatal(err)
	}
	return *checks
}

func TestDiscoveryContentConditions(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		args             []string
	}{
		{"AND pass", "Pear 42", "", []string{"--contains", "Pear", "--contains", "42", "--not-contains", "apple", "--matches", `^Pear \d+$`, "--not-matches", `^apple`}},
		{"contains case", "pear", "--contains #1", []string{"--contains", "Pear"}},
		{"second contains", "Pear", "--contains #2", []string{"--contains=Pear", "--contains=42"}},
		{"not contains case", "pear", "", []string{"--not-contains", "Pear"}},
		{"mixed ordering", "Pear", "--not-contains #2", []string{"--not-contains=apple", "--contains=Pear", "--not-contains=Pear", "--matches=^apple$"}},
		{"regexp unanchored", "ripe Pear!", "", []string{"--matches=Pear"}},
		{"regexp case", "pear", "--matches #1", []string{"--matches=Pear"}},
		{"regexp inline flags", "pear\n42", "", []string{"--matches=(?is)^PEAR.42$"}},
		{"second matches", "Pear", "--matches #2", []string{"--matches=Pear", "--matches=apple"}},
		{"negative regexp", "Pear", "--not-matches #1", []string{"--not-matches=^P.*r$"}},
		{"second negative regexp", "Pear", "--not-matches #2", []string{"--not-matches=apple", "--not-matches=Pear"}},
		{"whitespace literal", "a b", "", []string{"--contains= "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := parsedContentChecks(t, tc.args...)
			if got := checks.firstFailure(tc.body); got != tc.want {
				t.Fatalf("failure=%q, want %q", got, tc.want)
			}
		})
	}
}

func TestDiagnoseContentValidationBeforeNetwork(t *testing.T) {
	var hits atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer source.Close()
	for _, args := range [][]string{
		{"--contains="}, {"--not-contains="}, {"--matches="}, {"--not-matches="},
		{"--matches=private["}, {"--not-matches=private["},
		{"--contains=private", "--plan=missing.json"},
		{"--contains=private", "--print-config"},
		{"--matches=(?=private)"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var out, stderr bytes.Buffer
			err := diagnoseCommand(append([]string{"--url", source.URL}, args...), &out, &stderr)
			if err == nil {
				t.Fatal("invalid conditions accepted")
			}
			if strings.Contains(err.Error()+out.String()+stderr.String(), "private") {
				t.Fatal("condition value leaked")
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("requests=%d", hits.Load())
	}
}

func TestDiscoveryContentMismatchContinues(t *testing.T) {
	var hits atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body := "Pear fallback"
		if hits.Add(1) > 1 {
			body = "Pear 42"
		}
		_, _ = io.WriteString(w, body)
	}))
	defer source.Close()
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
	defer browser.Close()
	run := diagnosticRun{browser: browser, capture: testBrowserHeaders, fingerprints: fingerprints, budget: time.Second}
	report := run.discover(t.Context(), source.URL, parsedContentChecks(t, "--contains=Pear", "--not-contains=apple", "--not-contains=fallback", `--matches=\d+`), requestDefaults{TimeoutMS: 1000})
	if len(report.Attempts) != 3 {
		t.Fatalf("attempts=%+v", report.Attempts)
	}
	if report.Attempts[0].Outcome != "content_mismatch" || report.Attempts[0].ContentCheckFailed != "--not-contains #2" || report.Method != "tls_fingerprint" || hits.Load() < 2 {
		t.Fatalf("report=%+v requests=%d", report, hits.Load())
	}
	if report.Attempts[1].ContentCheckFailed != "" {
		t.Fatal("success retained failure label")
	}
	for _, asJSON := range []bool{false, true} {
		var out bytes.Buffer
		if err := writeDiscoveryReport(&out, report, asJSON); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "--not-contains #2") || strings.Contains(out.String(), "fallback") || strings.Contains(out.String(), "Pear") {
			t.Fatal(out.String())
		}
		if asJSON {
			var decoded discoveryReport
			if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.Attempts[0].ContentCheckFailed != "--not-contains #2" {
				t.Fatal(out.String())
			}
		}
	}
}

func TestDiscoveryContentPreservesOutcomePriority(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		status           int
	}{
		{"empty", "", "empty_body", 200},
		{"refusal", "Pear", "refusal", 403},
		{"challenge", "just a moment", "refusal", 200},
		{"source status", "Pear", "source_status", 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer source.Close()
			run := diagnosticRun{}
			_, operation := discoveryOperation("plain", "", source.URL)
			operation.TimeoutMS = 1000
			report := run.discoverStage(t.Context(), "plain", "plain", operation, parsedContentChecks(t, "--contains=missing"), diagnosticSolver{})
			if len(report.Attempts) != 1 {
				t.Fatal(report)
			}
			item := report.Attempts[0]
			if item.Outcome != tc.want || item.ContentCheckFailed != "" {
				t.Fatal(item)
			}
		})
	}
}

func TestDiscoveryContentTerminalFailureLabel(t *testing.T) {
	var out bytes.Buffer
	terminal := &discoveryTerminal{verbosity: 2, out: &out, width: 100}
	item := discoveryAttempt{Method: "plain", Route: "direct", SourceStatus: 200, Outcome: "content_mismatch", ContentCheckFailed: "--not-contains #2"}
	finish := terminal.attempt(item, &diagnosticTrace{phase: "body"})
	finish(item)
	if !strings.Contains(out.String(), "Failed --not-contains #2") {
		t.Fatal(out.String())
	}
}

func TestDiagnoseContentHelp(t *testing.T) {
	var out bytes.Buffer
	_ = diagnoseCommand([]string{"--help"}, io.Discard, &out)
	for _, flag := range []string{"-contains", "-not-contains", "-matches", "-not-matches", "repeatable, AND", "Go regexp", "case-sensitive"} {
		if !strings.Contains(out.String(), flag) {
			t.Fatalf("missing %s", flag)
		}
	}
}

func TestDiscoveryContentAllMethods(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<main>Pear 42</main>")
	}))
	defer source.Close()
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status":"ok","solution":{"status":200,"response":"<main>Pear 42</main>"}}`)
	}))
	defer solver.Close()
	for _, method := range []string{"plain", "tls_fingerprint", "flaresolverr", "browser"} {
		t.Run(method, func(t *testing.T) {
			run := diagnosticRun{solver: solver.URL}
			if method == "browser" {
				run.browser = newDiagnosticBrowserFetcher(browserExecutable(t))
				defer run.browser.Close()
			}
			run.fingerprints = newFingerprintPool()
			defer run.fingerprints.close()
			transport, operation := discoveryOperation(method, "", source.URL)
			operation.TimeoutMS = 10000
			for _, mismatch := range []bool{false, true} {
				args := []string{"--contains=Pear", "--not-contains=apple", `--matches=\d+`, "--not-matches=^apple"}
				want, label := "success", ""
				if mismatch {
					args = append(args, "--not-matches=Pear")
					want, label = "content_mismatch", "--not-matches #2"
				}
				report := run.discoverStage(t.Context(), method, transport, operation, parsedContentChecks(t, args...), diagnosticSolver{})
				if len(report.Attempts) != 1 {
					t.Fatal(report)
				}
				item := report.Attempts[0]
				if item.Outcome != want || item.ContentCheckFailed != label {
					t.Fatalf("method=%s attempt=%+v", method, item)
				}
			}
		})
	}
}

func TestDiscoveryContentNarrowTerminal(t *testing.T) {
	for _, route := range []string{"direct", "proxy:example"} {
		var out bytes.Buffer
		terminal := &discoveryTerminal{verbosity: 2, out: &out, width: 80}
		item := discoveryAttempt{Method: "tls_fingerprint", Route: route, SourceStatus: 200, Outcome: "content_mismatch", ContentCheckFailed: "--not-contains #2"}
		finish := terminal.attempt(item, &diagnosticTrace{phase: "body"})
		finish(item)
		for _, row := range strings.Split(out.String(), "\n") {
			row = row[strings.LastIndex(row, "\r")+1:]
			row = strings.ReplaceAll(row, "\x1b[2K", "")
			if strings.Contains(row, "Failed") && (len([]rune(row)) > 80 || !strings.Contains(row, route) || !strings.Contains(row, "Failed --not-contains #2")) {
				t.Fatalf("row=%q", row)
			}
		}
	}
}

func TestDiscoveryContentDecodedBody(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "Pear 42")
	}))
	defer source.Close()
	_, operation := discoveryOperation("plain", "", source.URL)
	operation.TimeoutMS = 1000
	operation.BodyEncoding = "base64"
	report := (diagnosticRun{}).discoverStage(t.Context(), "plain", "plain", operation, parsedContentChecks(t, "--contains=Pear", `--matches=^Pear \d+$`), diagnosticSolver{})
	if len(report.Attempts) != 1 || report.Attempts[0].Outcome != "success" {
		t.Fatal(report)
	}
}

func TestDiagnoseContentCommandUsesConditions(t *testing.T) {
	setDiagnosticConfig(t, `{"diagnose":{"solvers":[]}}`)
	browserExecutable(t)
	var hits atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body := "Pear fallback"
		if hits.Add(1) > 1 {
			body = "Pear 42"
		}
		_, _ = io.WriteString(w, body)
	}))
	defer source.Close()
	var out bytes.Buffer
	err := diagnoseCommand([]string{"--url", source.URL, "--contains=Pear", "--not-contains=apple", "--not-contains=fallback", `--matches=\d+`, "--not-matches=^apple", "--json"}, &out, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var report discoveryReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Attempts) != 3 {
		t.Fatal(out.String())
	}
	if report.Attempts[0].ContentCheckFailed != "--not-contains #2" || report.Method != "tls_fingerprint" || hits.Load() < 2 {
		t.Fatal(out.String())
	}
}
