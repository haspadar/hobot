package hobot

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestCompactVerdicts(t *testing.T) {
	for _, tc := range []struct {
		outcome string
		status  int
		want    string
	}{
		{"refusal", 403, "403 Forbidden"}, {"success", 200, "200 Matched"},
		{"source_status", 429, "429 Rate limit"}, {"timeout", 0, "Timeout"},
		{"content_mismatch", 200, "200 Mismatch"}, {"refusal", 200, "200 Challenge"},
		{"empty_body", 200, "200 Empty body"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			if got := compactVerdict(discoveryAttempt{Outcome: tc.outcome, SourceStatus: tc.status}); got != tc.want {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestCompactDiscoveryRowsAndCounts(t *testing.T) {
	var out bytes.Buffer
	view := &discoveryTerminal{out: &out, width: 100, started: time.Now()}
	view.compact = &discoveryCompact{terminal: view}
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer fixture.Close()
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	routes, err := (proxyConfig{Proxies: map[string]string{"auth": "http://name:secret@127.0.0.1:1", "down": dead.URL}}).routes()
	if err != nil {
		t.Fatal(err)
	}
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing"))
	defer browser.Close()
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	run := diagnosticRun{terminal: view, routes: routes, browser: browser, fingerprints: fingerprints, capture: testBrowserHeaders, budget: time.Second}
	// Bypass probes to model a proxy disappearing after successful probing.
	report := run.discoverRoutes(t.Context(), fixture.URL, nil, requestDefaults{TimeoutMS: 1000}, []string{"auth", "down", ""}, map[string]string{"User-Agent": "Fixture/1"})
	if len(report.Attempts) != 5 || view.total != 5 || len(view.compact.rows) != 5 {
		t.Fatalf("attempts=%d total=%d rows=%d", len(report.Attempts), view.total, len(view.compact.rows))
	}
	for i, row := range view.compact.rows {
		text := view.compact.row(i, row, 100)
		if !strings.Contains(text, fmt.Sprintf("%d/5", i+1)) {
			t.Fatal(text)
		}
	}
	if strings.Contains(out.String(), "secret") {
		t.Fatal("secret in progress")
	}
}

func TestCompactNarrowRows(t *testing.T) {
	var out bytes.Buffer
	view := &discoveryTerminal{out: &out, total: 3}
	c := &discoveryCompact{terminal: view}
	for _, width := range []int{1, 2, 8, 24, 40, 80} {
		row := c.row(1, discoveryRow{item: discoveryAttempt{Method: "tls_fingerprint", SourceStatus: 200, Outcome: "success"}}, width)
		if !utf8.ValidString(row) || utf8.RuneCountInString(row) > max(0, width-1) || strings.ContainsAny(row, "\r\n") {
			t.Fatalf("width=%d row=%q", width, row)
		}
	}
}

func TestCompactDetailsToggle(t *testing.T) {
	out := &bytes.Buffer{}
	view := &discoveryTerminal{out: out, width: 100}
	keys := make(chan byte)
	c := &discoveryCompact{terminal: view, keys: keys, headers: []string{"User-Agent: Fixture/1"}}
	stop := c.live(func() string { return "Capture headers" })
	keys <- 'd'
	stop()
	if !c.details || !strings.Contains(out.String(), "d hide details") || !strings.Contains(out.String(), "User-Agent: Fixture/1") {
		t.Fatal(out.String())
	}
	stop = c.live(func() string { return "plain" })
	keys <- 'd'
	stop()
	if c.details {
		t.Fatal("details did not collapse")
	}
}

func TestCompactReplayStorageWarningIsDeduplicated(t *testing.T) {
	dir := replayTestDirectory(t)
	if err := os.WriteFile(dir, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	o := replayFixtureOperation("http://127.0.0.1/page")
	item := discoveryAttempt{Method: "plain", Route: "direct", SourceStatus: 200, Outcome: "success", Operation: &o, Command: "curl safe"}
	var out bytes.Buffer
	view := &discoveryTerminal{out: &out, width: 100, started: time.Now()}
	c := &discoveryCompact{terminal: view}
	if err := c.finish(discoveryReport{Attempts: []discoveryAttempt{item, item, item}}); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "Replay unavailable:") != 1 {
		t.Fatal(out.String())
	}
}

func TestDiscoveryDeadlineBeatsBrowserCancellation(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	if got := discoveryOutcome(Result{}, context.Canceled, ctx); got != "timeout" {
		t.Fatal(got)
	}
}

func TestCompactColumnsStayAligned(t *testing.T) {
	view := &discoveryTerminal{total: 768}
	c := &discoveryCompact{terminal: view}
	for _, width := range []int{40, 60, 80, 100} {
		first := c.row(0, discoveryRow{item: discoveryAttempt{Method: "plain", Outcome: "success", SourceStatus: 200}}, width)
		last := c.row(767, discoveryRow{item: discoveryAttempt{Method: "browser", Outcome: "source_status", SourceStatus: 500}}, width)
		if strings.Index(first, "plain") != strings.Index(last, "browser") || strings.Index(first, "200") != strings.Index(last, "500") {
			t.Fatalf("width=%d first=%q last=%q", width, first, last)
		}
	}
}

func TestCompactShortScreensKeepCurrentActivity(t *testing.T) {
	for _, height := range []int{1, 2, 3, 4, 8} {
		var out bytes.Buffer
		view := &discoveryTerminal{out: &out, width: 40, height: height}
		c := &discoveryCompact{terminal: view, details: true, headers: []string{"User-Agent: Fixture/1", "Accept: text/html"}}
		c.draw("1/3 plain", 0)
		if !strings.Contains(out.String(), "1/3 plain") || strings.Count(out.String(), "\n") >= max(1, height-1) {
			t.Fatalf("height=%d output=%q", height, out.String())
		}
	}
}
