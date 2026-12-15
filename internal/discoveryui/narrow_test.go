package discoveryui

import (
	"github.com/gdamore/tcell/v2"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestNarrowAttemptKeepsStatus(t *testing.T) {
	for _, method := range []string{"plain", "tls_fingerprint", "cloudflare", "browser"} {
		for _, verdict := range []string{"200 Matched", "403 Forbidden", "429 Rate limit", "Timeout"} {
			label := attemptLabel(Block{Method: method, Verdict: verdict, Ordinal: 1, Elapsed: time.Second}, 4, 24)
			// Two tree levels and the expansion marker use six display columns.
			visible := []rune(label)
			if len(visible) > 18 {
				visible = visible[:18]
			}
			first := strings.Fields(verdict)[0]
			if !strings.Contains(string(visible), first) {
				t.Fatalf("status hidden for %s: %q", method, label)
			}
			if utf8.RuneCountInString(label) > 18 {
				t.Fatalf("label exceeds available width: %q", label)
			}
		}
	}
}

func TestNarrowScreenAfterResize(t *testing.T) {
	v, screen := startTestView(t)
	m := v.snapshot()
	m.Completed = true
	m.Total = 4
	m.Commands = []string{"hobot fetch --replay 0123456789abcdef01234567"}
	m.Attempts = []Block{
		{ID: "1", Method: "plain", Verdict: "403 Forbidden", Ordinal: 1},
		{ID: "2", Method: "tls_fingerprint", Verdict: "200 Matched", Ordinal: 2},
		{ID: "3", Method: "cloudflare", Verdict: "429 Rate limit", Ordinal: 3},
		{ID: "4", Method: "browser", Verdict: "Timeout", Ordinal: 4},
	}
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	screen.SetSize(24, 16)
	if err := screen.PostEvent(tcell.NewEventResize(24, 16)); err != nil {
		t.Fatal(err)
	}
	// A resize schedules a model render after tview updates widget rectangles.
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdate(func() {
		cells, width, height := screen.GetContents()
		var text strings.Builder
		for row := range height {
			for col := range width {
				runes := cells[row*width+col].Runes
				if len(runes) > 0 {
					text.WriteRune(runes[0])
				} else {
					text.WriteByte(' ')
				}
			}
			text.WriteByte('\n')
		}
		for _, want := range []string{"403 plain", "200 TLS", "429 solver", "Timeout browser", "Full commands on exit"} {
			if !strings.Contains(text.String(), want) {
				t.Errorf("missing %q after resize:\n%s", want, text.String())
			}
		}
	})
}
