package hobot

import (
	"strings"
	"testing"
	"time"

	"github.com/haspadar/hobot/internal/discoveryui"
	"github.com/rivo/uniseg"
)

func TestDiscoveryPermanentRowsKeepColumns(t *testing.T) {
	tree := discoveryTree{model: discoveryui.Model{Total: 24, Attempts: []discoveryui.Block{
		{Ordinal: 1, Method: "HTTP", Route: "direct", Verdict: "403 Forbidden", Elapsed: time.Second},
		{Ordinal: 2, Method: "HTTP + Solver", Route: "proxy 1 + FlareSolverr", Verdict: "200 Matched", Elapsed: 20 * time.Second, JSON: `{}`},
		{Ordinal: 3, Method: "TLS + Solver", Route: "proxy 2 + Byparr", Verdict: "429 Rate limit", Elapsed: 12345 * time.Second},
	}}}
	var text strings.Builder
	tree.printRows(&text, &text, &discoveryTerminal{})
	lines := strings.Split(strings.TrimSpace(text.String()), "\n")
	if len(lines) != 4 || lines[0] != "Attempts  3/24" {
		t.Fatalf("unexpected rows: %q", text.String())
	}
	statusColumn, timerEnd := -1, -1
	for i, verdict := range []string{"403 Forbidden", "200 Matched", "429 Rate limit"} {
		line := lines[i+1]
		index := strings.Index(line, verdict)
		if index < 0 {
			t.Fatalf("missing verdict: %q", line)
		}
		column, end := uniseg.StringWidth(line[:index]), uniseg.StringWidth(line)
		if statusColumn >= 0 && (column != statusColumn || end != timerEnd) {
			t.Fatalf("report columns moved: %q", text.String())
		}
		statusColumn, timerEnd = column, end
		if end > 100 || !strings.HasSuffix(line, "s") || strings.Contains(line, "j JSON") {
			t.Fatalf("invalid permanent row: %q", line)
		}
	}
	for _, route := range []string{"proxy 1 + FlareSolverr", "proxy 2 + Byparr"} {
		if !strings.Contains(text.String(), route) {
			t.Errorf("route missing: %q", route)
		}
	}
}
