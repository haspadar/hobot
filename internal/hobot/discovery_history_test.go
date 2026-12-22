package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPreferredDiscoveryAttempt(t *testing.T) {
	candidate := func(method, proxy string) discoveryAttempt {
		mode := "plain"
		if method == "browser" || method == "browser_headed" {
			mode = "browser"
		}
		return discoveryAttempt{Command: "safe", Method: method, Outcome: "success", Operation: &Operation{Mode: mode, Proxy: proxy, Request: &Request{URL: "https://example.org/"}}}
	}
	direct := candidate("plain", "")
	browser := candidate("browser", "birch")
	redacted := candidate("plain", "ash")
	redacted.Command = ""
	old := candidate("plain", "alder")
	old.Superseded = true
	skipped := candidate("plain", "elm")
	skipped.Outcome = "skipped"
	for _, tc := range []struct {
		name  string
		items []discoveryAttempt
		want  int
	}{
		{"usable before redacted", []discoveryAttempt{redacted, direct}, 1},
		{"proxy before direct", []discoveryAttempt{direct, browser}, 1},
		{"cost within proxy", []discoveryAttempt{browser, candidate("tls_fingerprint", "oak"), candidate("plain", "elm")}, 2},
		{"first equal route", []discoveryAttempt{direct, candidate("plain", "oak"), candidate("plain", "elm")}, 1},
		{"headed proxy before direct", []discoveryAttempt{direct, candidate("browser_headed", "oak")}, 1},
		{"prefer headless", []discoveryAttempt{candidate("browser_headed", ""), candidate("browser", "")}, 1},
		{"prefer HTTP solver", []discoveryAttempt{candidate("cloudflare_tls", ""), candidate("cloudflare", "")}, 1},
		{"solver before browser", []discoveryAttempt{candidate("browser", ""), candidate("cloudflare", "")}, 1},
		{"ignore old and skipped", []discoveryAttempt{old, skipped, direct}, 2},
		{"no recommendation", []discoveryAttempt{old, skipped, {}}, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := preferredDiscoveryAttempt(tc.items); got != tc.want {
				t.Fatalf("index %d, want %d", got, tc.want)
			}
		})
	}
}

func TestDiscoveryJSONPreservesEscapes(t *testing.T) {
	data := `{"key":"a\":2 true","flag":false,"count":120,"nested":[null,"23"]}`
	terminal := discoveryTerminal{color: true}
	got := terminal.operationJSON(data)
	if !strings.Contains(got, "\x1b[36m") || !strings.Contains(got, "\x1b[32m") {
		t.Fatalf("colors missing: %q", got)
	}
	clean := strings.NewReplacer("\x1b[36m", "", "\x1b[32m", "", "\x1b[35m", "", "\x1b[33m", "", "\x1b[0m", "").Replace(got)
	if clean != data {
		t.Fatalf("altered JSON: %q", clean)
	}
}

func TestDiscoveryReportReplacesPreviousRun(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", home)
	t.Setenv("HOBOT_REPORT_DIR", "")
	t.Setenv("NO_COLOR", "")
	tree := discoveryTree{started: time.Now()}
	var out strings.Builder
	for _, reason := range []string{"budget", "cancelled"} {
		out.Reset()
		if err := tree.printResults(&out, discoveryReport{StopReason: reason}); err != nil {
			t.Fatal(err)
		}
	}
	_, path, ok := strings.Cut(out.String(), "\n\n\x1b[1;36mReport:\x1b[0m ")
	if !ok {
		t.Fatalf("missing highlighted path: %q", out.String())
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 1 || strings.TrimSpace(path) != home+"/"+entries[0].Name() {
		t.Fatalf("expected one report in %s, got %v (%v)", home, entries, err)
	}
	raw, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil {
		t.Fatal(err)
	}
	var got discoveryHistory
	if err = json.Unmarshal(raw, &got); err != nil || got.Report.StopReason != "cancelled" {
		t.Fatalf("report: %s (%v)", raw, err)
	}
}

func TestDiscoveryReportOccupiedPath(t *testing.T) {
	shared, private := t.TempDir(), t.TempDir()
	name := "hobot.json"
	if err := os.Mkdir(filepath.Join(shared, name), 0700); err != nil {
		t.Fatal(err)
	}
	path, err := (discoveryHistory{}).saveWithFallback(shared, private)
	if err != nil || path != filepath.Join(private, name) {
		t.Fatalf("fallback report: %q (%v)", path, err)
	}
}

func TestDiscoveryReportPreservesUnrelatedFile(t *testing.T) {
	shared, private := t.TempDir(), t.TempDir()
	path := filepath.Join(shared, "hobot.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := (discoveryHistory{}).saveWithFallback(shared, private); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "{}" {
		t.Fatalf("unrelated file changed: %q (%v)", data, err)
	}
}

func TestDiscoverySharedReport(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOBOT_REPORT_DIR", dir)
	for range 2 {
		path, err := (discoveryHistory{}).save()
		if err != nil || path != filepath.Join(dir, "report.json") {
			t.Fatalf("shared report: %q (%v)", path, err)
		}
	}
}

type skipObserver struct{ skip func() }

func (o *skipObserver) observe(event discoveryEvent) {
	if e, ok := event.(discoveryAttemptStarted); ok {
		o.skip = e.skip
		e.skip()
	}
}

func TestSkipCancelsOnlyCurrentRow(t *testing.T) {
	observer := &skipObserver{}
	run := diagnosticRun{observer: observer}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	transport, operation := discoveryOperation("plain", "", "http://127.0.0.1:1/")
	shippedConfiguration().RequestDefaults.apply(&operation)
	result := run.discoverStage(ctx, "plain", transport, operation, discoveryContentChecks{}, diagnosticSolver{})
	if len(result.Attempts) != 1 || result.Attempts[0].Outcome != "skipped" || result.Attempts[0].Operation != nil || result.StopReason != "" {
		t.Fatalf("unexpected skipped result: %+v", result)
	}
	observer.skip()
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
}

func TestRedactedDiscoveryResultIsOnlyATemplate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", home)
	t.Setenv("HOBOT_REPORT_DIR", "")
	t.Setenv("NO_COLOR", "1")
	op := &Operation{Mode: "browser", BrowserMode: "headed", Proxy: "oak", TimeoutMS: 10000, Request: &Request{URL: "https://example.org/redacted"}}
	report := discoveryReport{URLRedacted: true, Operation: op, Attempts: []discoveryAttempt{{Method: "browser_headed", Outcome: "success", SourceStatus: 200, Operation: op}}}
	tree := discoveryTree{started: time.Now()}
	var out strings.Builder
	if err := tree.printResults(&out, report); err != nil {
		t.Fatal(err)
	}
	text, path, ok := strings.Cut(out.String(), "\n\nReport: ")
	if !ok || !strings.Contains(text, `"url": "REPLACE_WITH_TESTED_URL"`) || strings.Contains(text, op.Request.URL) {
		t.Fatalf("unsafe template: %q", out.String())
	}
	raw, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, `"browser_mode": "headed"`) || !strings.Contains(text, `"proxy": "oak"`) || !strings.Contains(text, `"timeout_ms": 10000`) {
		t.Fatalf("template: %s", text)
	}
	var history discoveryHistory
	if err = json.Unmarshal(raw, &history); err != nil {
		t.Fatal(err)
	}
	template := history.Report.OperationTemplate
	if template == nil || template.Request == nil || template.Request.URL != "REPLACE_WITH_TESTED_URL" || template.Proxy != "oak" || template.TimeoutMS != 10000 || strings.Contains(string(raw), op.Request.URL) {
		t.Fatalf("private template: %s", raw)
	}
	if strings.Contains(string(raw), `"operation"`) {
		t.Fatalf("redacted replay in report: %s", raw)
	}
}

func TestDiscoverySummaryPreservesSelectedOperation(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	const url = "https://example.org/pear"
	for _, method := range []string{"plain", "tls_fingerprint", "cloudflare", "cloudflare_tls", "browser", "browser_headed"} {
		t.Run(method, func(t *testing.T) {
			t.Setenv("HOBOT_REPORT_DIR", t.TempDir())
			_, op := discoveryOperation(method, "oak", url)
			if op.Request.Cloudflare {
				op.Request.Cloudflare = false
				op.Request.Solver = "lime"
			}
			op.Request.Headers = map[string]string{"Accept": "text/html", "User-Agent": "Pear/1", "Accept-Language": "en"}
			if op.Mode == "plain" {
				op.Retry = optionalBool{set: true}
				op.idleTimeoutSet = true
			}
			op.TimeoutMS = 12345
			a := discoveryAttempt{Method: method, SourceStatus: 200, Outcome: "success", Command: "safe", Operation: &op}
			var out strings.Builder
			tree := discoveryTree{started: time.Now()}
			if err := tree.printResults(&out, discoveryReport{Attempts: []discoveryAttempt{a}}); err != nil {
				t.Fatal(err)
			}
			text, path, ok := strings.Cut(out.String(), "\n\nReport: ")
			start := strings.IndexByte(text, '{')
			if !ok || start < 0 {
				t.Fatal(out.String())
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, []byte(text[start:])); err != nil {
				t.Fatal(err)
			}
			want, err := json.Marshal(op)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(compact.Bytes(), want) {
				t.Fatalf("client JSON: %s", compact.String())
			}
			if _, err := decodeOperation(strings.NewReader(compact.String())); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(strings.TrimSpace(path))
			if err != nil {
				t.Fatal(err)
			}
			var history discoveryHistory
			if err = json.Unmarshal(raw, &history); err != nil {
				t.Fatal(err)
			}
			full := history.Report.Operation
			if full == nil || full.Request == nil || full.Proxy != "oak" || full.TimeoutMS != 12345 || full.Request.Headers["Accept"] != "text/html" || history.Report.OperationTemplate != nil {
				t.Fatalf("tested settings lost: %s", raw)
			}
		})
	}
}

func TestDiscoverySummaryRejectsCredentialHeaders(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOBOT_REPORT_DIR", dir)
	_, op := discoveryOperation("plain", "oak", "https://example.org/pear")
	op.Request.Headers = map[string]string{"Authorization": "private-token"}
	attempt := discoveryAttempt{Method: "plain", Outcome: "success", SourceStatus: 200, Command: "unsafe", Operation: &op}
	var out strings.Builder
	tree := discoveryTree{started: time.Now()}
	if err := tree.printResults(&out, discoveryReport{Operation: &op, Attempts: []discoveryAttempt{attempt}}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "private-token") || bytes.Contains(raw, []byte("private-token")) {
		t.Fatal("credential leaked in summary or report")
	}
}
