package hobot

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/haspadar/hobot/internal/discoveryui"
)

func TestDiscoveryOutcomePresentations(t *testing.T) {
	for _, tc := range []struct {
		outcome       string
		status        int
		label, detail string
		tone          discoveryui.Tone
	}{
		{"success", 200, "200 Matched", "success: matching content", discoveryui.Good},
		{"refusal", 403, "403 Forbidden", "source refusal or challenge", discoveryui.Warning},
		{"source_status", 429, "429 Rate limit", "source status outside 2xx", discoveryui.Warning},
		{"timeout", 0, "Timeout", "timeout", discoveryui.Bad},
		{"cancelled", 0, "Cancelled", "cancelled", discoveryui.Bad},
		{"content_mismatch", 200, "200 Mismatch", "content did not match", discoveryui.Warning},
		{"empty_body", 200, "200 Empty body", "empty response", discoveryui.Warning},
		{"error", 0, "Error", "execution error", discoveryui.Bad},
		{"unsafe_method_blocked", 0, "Unsafe method blocked", "unsafe network method blocked", discoveryui.Bad},
		{"child_target_blocked", 0, "Child target blocked", "browser child target blocked", discoveryui.Bad},
		{"proxy_unavailable", 0, "Proxy offline", "proxy connection unavailable", discoveryui.Bad},
		{"headers_unavailable", 0, "Headers unavailable", "no usable Chromium User-Agent (check Chrome and the display)", discoveryui.Bad},
	} {
		t.Run(tc.outcome, func(t *testing.T) {
			item := discoveryAttempt{Method: "plain", Route: "direct", Outcome: tc.outcome, SourceStatus: tc.status}
			report := discoveryReport{Attempts: []discoveryAttempt{item}}
			t.Run("json", func(t *testing.T) {
				var out bytes.Buffer
				if err := writeDiscoveryReport(&out, report, true); err != nil {
					t.Fatal(err)
				}
				var got discoveryReport
				if err := json.Unmarshal(out.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				if len(got.Attempts) != 1 || got.Attempts[0].Outcome != tc.outcome || got.Attempts[0].SourceStatus != tc.status {
					t.Fatal(out.String())
				}
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(out.Bytes(), &fields); err != nil {
					t.Fatal(err)
				}
				if len(fields) != 1 {
					t.Fatalf("unexpected JSON presentation fields: %s", &out)
				}
			})
			t.Run("file", func(t *testing.T) {
				var out bytes.Buffer
				if err := writeDiscoveryReport(&out, report, false); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(out.String(), tc.detail) {
					t.Fatal(out.String())
				}
			})
			t.Run("verbose", func(t *testing.T) {
				var out bytes.Buffer
				terminal := &discoveryTerminal{out: &out, plain: true, verbosity: 2}
				terminal.observe(discoveryAttemptStarted{item: item, trace: &diagnosticTrace{}})
				terminal.observe(discoveryAttemptFinished{item: item})
				if !strings.Contains(out.String(), tc.detail) {
					t.Fatal(out.String())
				}
			})
			t.Run("tree", func(t *testing.T) {
				tree := &discoveryTree{view: discoveryui.New(func() {}, false)}
				tree.observe(discoveryAttemptStarted{item: item})
				tree.observe(discoveryAttemptFinished{item: item})
				if len(tree.model.Attempts) != 1 {
					t.Fatal("missing attempt")
				}
				got := tree.model.Attempts[0]
				if got.Verdict != tc.label || got.Tone != tc.tone {
					t.Fatalf("verdict=%q tone=%v", got.Verdict, got.Tone)
				}
			})
		})
	}
}

func TestDiscoveryMixedFailureSummary(t *testing.T) {
	report := discoveryReport{StopReason: "no_match", Attempts: []discoveryAttempt{{Outcome: "timeout"}, {Outcome: "refusal"}, {Outcome: "timeout"}, {Outcome: "content_mismatch"}}}
	want := "2 attempts timed out; 1 attempt refused; 1 attempt did not match content"
	if got := discoveryStopDescription(report); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestDiscoveryStopRetainsSuccess(t *testing.T) {
	for _, reason := range []string{"budget", "cancelled", "unsafe_method_blocked"} {
		t.Run(reason, func(t *testing.T) {
			report := discoveryReport{StopReason: reason, Attempts: []discoveryAttempt{{Method: "plain", Outcome: "success", SourceStatus: 200}, {Method: "browser", Outcome: reason}}}
			var out bytes.Buffer
			if err := writeDiscoverySummary(&out, report); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "Matched content via plain") || !strings.Contains(out.String(), "Stopped: "+discoveryStopText(reason)) {
				t.Fatal(out.String())
			}
			err := discoveryCompletionError(report)
			if err == nil || !strings.Contains(err.Error(), "1 successful attempt") || strings.Contains(err.Error(), "without a result") {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestDiscoveryJSONTimeoutContract(t *testing.T) {
	var out bytes.Buffer
	report := discoveryReport{StopReason: "no_match", Attempts: []discoveryAttempt{{Method: "plain", Route: "direct", Outcome: "timeout"}}}
	if err := writeDiscoveryReport(&out, report, true); err != nil {
		t.Fatal(err)
	}
	want := `{"attempts":[{"method":"plain","route":"direct","outcome":"timeout"}],"stop_reason":"no_match"}`
	var compact bytes.Buffer
	if err := json.Compact(&compact, out.Bytes()); err != nil {
		t.Fatal(err)
	}
	if compact.String() != want {
		t.Fatal(compact.String())
	}
}

func TestDiscoverySummaryTimeouts(t *testing.T) {
	var out bytes.Buffer
	report := discoveryReport{StopReason: "no_match", Attempts: []discoveryAttempt{{Method: "plain", Outcome: "timeout"}, {Method: "tls_fingerprint", Outcome: "timeout"}, {Method: "browser", Outcome: "timeout"}}}
	if err := writeDiscoverySummary(&out, report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "3 attempts timed out") || strings.Contains(out.String(), "matching content") {
		t.Fatal(out.String())
	}
}
