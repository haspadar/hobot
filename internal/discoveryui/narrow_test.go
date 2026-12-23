package discoveryui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestNarrowAttemptKeepsStatus(t *testing.T) {
	for _, method := range []string{"HTTP", "TLS profile", "Solver", "Chromium"} {
		for _, verdict := range []string{"200 Matched", "403 Forbidden", "429 Rate limit", "Timeout"} {
			label := AttemptLabel(Block{Method: method, Verdict: verdict, Ordinal: 1, Elapsed: time.Second}, 4, 24)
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
	m.Attempts = []Block{
		{ID: "1", Method: "HTTP", Verdict: "403 Forbidden", Ordinal: 1},
		{ID: "2", Method: "TLS profile", Verdict: "200 Matched", Ordinal: 2, JSON: "{}"},
		{ID: "3", Method: "Solver", Verdict: "429 Rate limit", Ordinal: 3},
		{ID: "4", Method: "Chromium", Verdict: "Timeout", Ordinal: 4},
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
		for _, want := range []string{"403 HTTP", "200 TLS", "429 Solver", "Timeout Chromium", "Ctrl+C stop"} {
			if !strings.Contains(text.String(), want) {
				t.Errorf("missing %q after resize:\n%s", want, text.String())
			}
		}
	})
}

func TestRouteColumnsAlignAcrossMethods(t *testing.T) {
	for _, width := range []int{60, 75, 76, 77, 78, 79, 80, 90, 120} {
		column := -1
		for _, method := range []string{"HTTP", "TLS profile", "Solver", "Chromium"} {
			label := AttemptLabel(Block{Method: method, Route: "proxy 2", Verdict: "Unsafe method blocked", Ordinal: 1}, 20, width)
			current := strings.Index(label, "proxy 2")
			if column >= 0 && current != column {
				t.Fatalf("width %d: route moved: %q", width, label)
			}
			column = current
			if uniseg.StringWidth(label) > width-6 {
				t.Fatalf("width %d exceeded: %q", width, label)
			}
		}
	}
}
