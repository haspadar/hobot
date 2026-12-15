package hobot

import (
	"context"
	"github.com/haspadar/hobot/internal/discoveryui"
	"os"
	"strings"
	"testing"
	"time"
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

func TestDiscoveryDeadlineBeatsBrowserCancellation(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	if got := discoveryOutcome(Result{}, context.Canceled, ctx); got != "timeout" {
		t.Fatal(got)
	}
}

func TestReplayStorageWarningIsDeduplicated(t *testing.T) {
	dir := replayTestDirectory(t)
	if err := os.WriteFile(dir, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	o := replayFixtureOperation("http://127.0.0.1/page")
	item := discoveryAttempt{Method: "plain", Route: "direct", SourceStatus: 200, Outcome: "success", Operation: &o, Command: "curl safe"}
	lines := prepareDiscoveryReplay(discoveryReport{Attempts: []discoveryAttempt{item, item, item}})
	if strings.Count(strings.Join(lines, "\n"), "Replay unavailable:") != 1 {
		t.Fatal(lines)
	}
}

func TestTreeAdapterAllowsOnlyPortableHeaders(t *testing.T) {
	view := discoveryui.New(func() {}, false)
	adapter := &discoveryTree{view: view}
	adapter.observe(discoveryHeadersFinished{headers: map[string]string{"Cookie": "hidden-cookie", "Authorization": "hidden-token", "User-Agent": "Fixture/1\x1b[31m", "Accept": "text/html"}})
	text := strings.Join(adapter.model.Headers.Details, "\n")
	if strings.Contains(text, "hidden") || strings.ContainsRune(text, '\x1b') || !strings.Contains(text, "User-Agent: Fixture/1") {
		t.Fatal(text)
	}
}

func TestTreeAdapterEndsFailedHeaderCapture(t *testing.T) {
	adapter := &discoveryTree{view: discoveryui.New(func() {}, false)}
	adapter.observe(discoveryHeadersStarted{})
	adapter.observe(discoveryHeadersFinished{})
	if adapter.model.Headers.Label != "Headers  unavailable" {
		t.Fatal(adapter.model.Headers.Label)
	}
}
