package discoveryui

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

func TestAttemptStatusAndTimerColumns(t *testing.T) {
	for _, width := range []int{56, 60, 61, 62, 69, 70, 77, 78, 79, 89, 90, 94, 100, 120, 300} {
		for _, total := range []int{24, 1000} {
			t.Run(fmt.Sprintf("%d/%d", width, total), func(t *testing.T) {
				statusColumn, timerEnd := -1, -1
				for _, method := range []string{"HTTP", "TLS profile", "HTTP + Solver", "TLS + Solver", "Chromium headless", "Chromium headed"} {
					for _, route := range []string{"direct", "proxy 1 + FlareSolverr", "proxy 2 + Byparr", "proxy 100 + VeryLongSolverNameThatDoesNotFit", "代理 é 👩‍💻 + Решатель"} {
						for _, elapsed := range []time.Duration{400 * time.Millisecond, 20 * time.Second, 12345 * time.Second} {
							block := Block{Ordinal: 9, Method: method, Route: route, Verdict: "403 Forbidden", Elapsed: elapsed}
							label := AttemptLabel(block, total, width)
							index := strings.Index(label, "403 Forbidden")
							if index < 0 {
								t.Fatalf("status absent: %q", label)
							}
							column := uniseg.StringWidth(label[:index])
							end := uniseg.StringWidth(label)
							if statusColumn >= 0 && (column != statusColumn || end != timerEnd) {
								t.Fatalf("columns moved from %d/%d to %d/%d: %q", statusColumn, timerEnd, column, end, label)
							}
							statusColumn, timerEnd = column, end
							if !strings.HasSuffix(label, fmt.Sprintf("%.1fs", elapsed.Seconds())) || end > width-6 || !utf8.ValidString(label) {
								t.Fatalf("invalid label: %q", label)
							}
						}
					}
				}
			})
		}
	}
}

func TestAttemptUnsafeVerdictFits(t *testing.T) {
	for _, width := range []int{56, 60, 62, 70, 78, 80, 90, 100, 120} {
		label := AttemptLabel(Block{Method: "Chromium headed", Route: "direct", Verdict: "Unsafe method blocked"}, 24, width)
		if !strings.Contains(label, "Unsafe method blocked") {
			t.Fatalf("width %d truncated verdict: %q", width, label)
		}
	}
}

func TestWideAttemptTableStaysCompact(t *testing.T) {
	block := Block{Method: "HTTP + Solver", Route: "proxy 1 + FlareSolverr", Verdict: "200 Matched", Ordinal: 3, Elapsed: time.Second}
	for _, total := range []int{24, 1000} {
		want := AttemptLabel(block, total, 120)
		for _, width := range []int{160, 240, 1000} {
			if got := AttemptLabel(block, total, width); got != want {
				t.Fatalf("table expanded at %d: %q != %q", width, got, want)
			}
		}
	}
}

func TestAttemptLabelsFitEveryWidth(t *testing.T) {
	for width := range 130 {
		for _, started := range []time.Time{{}, time.Now()} {
			label := AttemptLabel(Block{Method: "Chromium headed with a long suffix", Route: strings.Repeat("代理 é 👩‍💻", 8), Verdict: "429 Rate limit with a long description", Started: started, SolverAttempt: 12, SolverTotal: 30, Elapsed: 12345 * time.Second}, 1000, width)
			if uniseg.StringWidth(label) > max(0, width-6) || !utf8.ValidString(label) {
				t.Fatalf("width %d exceeded: %q", width, label)
			}
		}
	}
}

func TestAttemptTruncationPreservesGraphemes(t *testing.T) {
	for _, tc := range []struct {
		route, want string
	}{
		{"代理代理代理代理", "代理代…"},
		{strings.Repeat("é", 10), "éééééé…"},
		{strings.Repeat("👩‍💻", 8), "👩‍💻👩‍💻👩‍💻…"},
	} {
		label := AttemptLabel(Block{Method: "HTTP", Route: tc.route, Verdict: "403 Forbidden"}, 24, 40)
		if !strings.Contains(label, tc.want) {
			t.Errorf("grapheme lost: %q, want %q", label, tc.want)
		}
	}
}

func TestNarrowSolverKeepsProgressAndTimer(t *testing.T) {
	for _, width := range []int{24, 32, 40, 50, 55} {
		label := AttemptLabel(Block{Method: "HTTP + Solver", Route: "proxy 1 + FlareSolverr", Started: time.Now(), SolverAttempt: 2, SolverTotal: 3, Elapsed: 8 * time.Second}, 24, width)
		if !strings.Contains(label, "2/3") || !strings.HasSuffix(label, "8.0s") || uniseg.StringWidth(label) > width-6 {
			t.Errorf("progress lost at %d: %q", width, label)
		}
	}
}

func TestTimerAndCompletedRowsShareColumns(t *testing.T) {
	v, screen := startTestView(t)
	for _, width := range []int{60, 80, 100, 240} {
		screen.SetSize(width, 20)
		block := Block{ID: "active", Ordinal: 1, Method: "HTTP + Solver", Route: "proxy 1 + FlareSolverr", Started: time.Now().Add(-2 * time.Second), SolverAttempt: 2, SolverTotal: 3}
		m := Model{Total: 24, Attempts: []Block{block}}
		v.Update(m)
		v.app.QueueUpdateDraw(func() { v.width = width })
		v.app.QueueUpdateDraw(v.render)
		v.app.QueueUpdate(func() {
			before := v.labels[v.nodes[block.ID]]
			v.renderStatus()
			after := v.labels[v.nodes[block.ID]]
			if strings.Index(before, "try 2/3") != strings.Index(after, "try 2/3") || uniseg.StringWidth(before) != uniseg.StringWidth(after) || !strings.Contains(after, "try 2/3") {
				t.Errorf("timer moved columns at %d: %q -> %q", width, before, after)
			}
		})
		block.Started = time.Time{}
		block.JSON = `{"mode":"plain"}`
		block.Verdict = "200 Matched"
		block.Elapsed = 3 * time.Second
		m.Attempts = []Block{block}
		m.Completed = true
		v.Update(m)
		v.app.QueueUpdateDraw(v.render)
		v.app.QueueUpdate(func() {
			label := v.labels[v.nodes[block.ID]]
			if !strings.Contains(label, "200 Matched") || !strings.Contains(label, "3.0s") || strings.Contains(label, "try 2/3") {
				t.Errorf("completed row stale at %d: %q", width, label)
			}
			if strings.Contains(label, "j JSON") != (width >= 90) || uniseg.StringWidth(label) > width-6 {
				t.Errorf("JSON hint does not fit at %d: %q", width, label)
			}
		})
	}
}
