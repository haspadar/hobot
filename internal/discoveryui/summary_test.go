package discoveryui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
)

func TestSummaryValueIsVisibleAndExpands(t *testing.T) {
	v, screen := startTestView(t)
	value := "User-Agent: " + strings.Repeat("Fixture/1 ", 12)
	m := v.snapshot()
	m.Headers = Block{Label: "Headers", Preview: []string{value}}
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	var text string
	v.app.QueueUpdate(func() {
		if !v.headers.IsExpanded() || len(v.headers.GetChildren()) != 1 {
			t.Error("header value hidden")
			return
		}
		node := v.headers.GetChildren()[0]
		text = node.GetText()
		if !strings.Contains(text, "…") || uniseg.StringWidth(text) > v.width-4 {
			t.Errorf("unbounded summary: %q", text)
		}
		v.tree.SetCurrentNode(node)
	})
	selected := onSelect(v)
	screen.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitTestEvent(t, selected)
	v.app.QueueUpdate(func() {
		node := v.headers.GetChildren()[0]
		if !node.IsExpanded() {
			t.Error("value did not expand")
		}
		var lines []string
		for _, child := range node.GetChildren() {
			lines = append(lines, child.GetText())
		}
		if strings.ReplaceAll(strings.Join(lines, ""), " ", "") != strings.ReplaceAll(value, " ", "") {
			t.Errorf("full value lost: %v", lines)
		}
	})
	screen.SetSize(40, 24)
	v.app.QueueUpdateDraw(func() { v.width = 40; v.render() })
	v.app.QueueUpdate(func() {
		node := v.headers.GetChildren()[0]
		if !node.IsExpanded() || !strings.Contains(node.GetText(), "…") {
			t.Errorf("resize lost fold: %q", node.GetText())
		}
	})
}

func TestSummaryTruncationPreservesTerminalCells(t *testing.T) {
	for _, value := range []string{strings.Repeat("代理", 10), strings.Repeat("é", 30), strings.Repeat("👩‍💻", 20)} {
		for width := 1; width < 40; width++ {
			got := SummaryLabel(value, width)
			if uniseg.StringWidth(got) > width {
				t.Fatalf("width=%d value=%q", width, got)
			}
			if uniseg.StringWidth(value) > width && !strings.HasSuffix(got, "…") {
				t.Fatalf("ellipsis absent: %q", got)
			}
		}
	}
}
