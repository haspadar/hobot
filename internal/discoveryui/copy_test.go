package discoveryui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestClipboardUsesNativeSelection(t *testing.T) {
	v, screen := startTestView(t)
	m := v.snapshot()
	m.Total = 2
	m.Attempts = []Block{
		{ID: "1", Ordinal: 1, Method: "HTTP", Verdict: "200 Matched", Command: "curl first", JSON: `{"mode":"plain"}`},
		{ID: "2", Ordinal: 2, Method: "Chromium", Verdict: "200 Matched", Command: "curl second", JSON: `{"mode":"browser"}`},
	}
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdate(func() {
		// Use native hit testing, then native keyboard movement from the clicked row.
		cells, width, height := screen.GetContents()
		row := -1
		for y := 0; y < height; y++ {
			var line strings.Builder
			for x := 0; x < width; x++ {
				r := cells[y*width+x].Runes
				if len(r) > 0 {
					line.WriteRune(r[0])
				}
			}
			if strings.Contains(line.String(), "Chromium") {
				row = y
				break
			}
		}
		if row < 0 {
			t.Error("browser row absent")
			return
		}
		v.tree.MouseHandler()(tview.MouseLeftClick, tcell.NewEventMouse(5, row, tcell.Button1, tcell.ModNone), func(_ tview.Primitive) {})
		v.input(tcell.NewEventKey(tcell.KeyRune, 'c', tcell.ModNone))
		if got := string(screen.GetClipboardData()); got != "curl second" {
			t.Errorf("click clipboard=%q", got)
		}
		v.tree.InputHandler()(tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone), func(_ tview.Primitive) {})
	})
	v.app.QueueUpdateDraw(func() {})
	v.app.QueueUpdate(func() {
		v.input(tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModNone))
		if got := string(screen.GetClipboardData()); got != `{"mode":"plain"}` {
			t.Errorf("arrow clipboard=%q", got)
		}
	})
}

func TestAttemptColumnsStayStable(t *testing.T) {
	for _, width := range []int{50, 100} {
		for _, total := range []int{100, 1000} {
			position := -1
			for _, ordinal := range []int{9, 10, 99, 100} {
				label := AttemptLabel(Block{Ordinal: ordinal, Method: "HTTP", Verdict: "200 Matched", Elapsed: time.Second}, total, width)
				current := strings.Index(label, "HTTP")
				if current < 0 {
					t.Fatalf("method absent: %q", label)
				}
				if position >= 0 && current != position {
					t.Fatalf("method column moved: %q", label)
				}
				position = current
			}
		}
	}
}

func TestResizeRewrapsDetailsAndAllowsTheirEnd(t *testing.T) {
	v, screen := startTestView(t)
	m := v.snapshot()
	m.Total = 1
	m.Attempts = []Block{{ID: "1", Ordinal: 1, Method: "HTTP", Verdict: "200 Matched", Command: "curl " + strings.Repeat("long ", 100) + "tail-marker", JSON: `{"mode":"plain"}`}}
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	for _, width := range []int{100, 80, 100, 24} {
		screen.SetSize(width, 12)
		v.app.QueueUpdate(func() { v.width = width; v.render(); v.nodes["1"].SetExpanded(true) })
		v.app.QueueUpdateDraw(func() {})
		v.app.QueueUpdate(func() {
			node := v.nodes["1"]
			if selected := v.tree.GetCurrentNode(); selected != v.nodes["1"] && v.blocks[selected].ID != "1" {
				t.Error("resize lost attempt selection")
			}
			screen.SetClipboard(nil)
			v.input(tcell.NewEventKey(tcell.KeyRune, 'c', tcell.ModNone))
			if string(screen.GetClipboardData()) != m.Attempts[0].Command {
				t.Error("resize lost clipboard command")
			}
			hint := strings.Contains(node.GetText(), "c curl")
			if hint != (width >= 90) {
				t.Errorf("stale hint at %d: %s", width, node.GetText())
			}
			for _, child := range node.GetChildren() {
				if tview.TaggedStringWidth(child.GetText()) > width-8 {
					t.Errorf("detail exceeds %d: %s", width, child.GetText())
				}
			}
		})
		v.app.QueueUpdateDraw(func() {})
		v.app.QueueUpdate(func() {
			v.tree.InputHandler()(tcell.NewEventKey(tcell.KeyEnd, 0, tcell.ModNone), func(_ tview.Primitive) {})
		})
		v.app.QueueUpdateDraw(func() {})
		v.app.QueueUpdate(func() {
			children := v.nodes["1"].GetChildren()
			if len(children) == 0 {
				t.Error("empty details")
				return
			}
			if v.tree.GetScrollOffset() < len(children)-10 {
				t.Error("end of expanded details inaccessible")
			}
			v.tree.SetCurrentNode(children[len(children)-1])
		})
	}
}

func TestClipboardHintUsesNeutralDim(t *testing.T) {
	v, screen := startTestView(t)
	m := v.snapshot()
	m.Total = 1
	m.Attempts = []Block{{ID: "1", Ordinal: 1, Method: "HTTP", Verdict: "200 Matched", Command: "curl safe", JSON: `{}`}}
	screen.SetSize(120, 24)
	v.app.QueueUpdateDraw(func() { v.color = true; v.width = 120 })
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdate(func() {
		cells, width, height := screen.GetContents()
		found := false
		for y := 0; y < height; y++ {
			var row strings.Builder
			for x := 0; x < width; x++ {
				r := cells[y*width+x].Runes
				if len(r) > 0 {
					row.WriteRune(r[0])
				} else {
					row.WriteByte(' ')
				}
			}
			if !strings.Contains(row.String(), "HTTP") {
				continue
			}
			index := strings.Index(row.String(), "c curl")
			if index < 0 {
				continue
			}
			found = true
			fg, _, attrs := cells[y*width+index].Style.Decompose()
			if attrs&tcell.AttrDim == 0 || fg != tcell.ColorDefault {
				t.Errorf("hint foreground=%v attributes=%v", fg, attrs)
			}
		}
		if !found {
			t.Error("hint absent")
		}
	})
}

func TestCopyControls(t *testing.T) {
	v, screen := startTestView(t)
	m := v.snapshot()
	m.Completed = true
	m.Total = 2
	safe := Block{ID: "page", Label: "Page", Command: "curl " + strings.Repeat("wide", 20), JSON: `{"mode":"plain"}`}
	m.Attempts = []Block{safe, {ID: "hidden", Label: "Hidden", JSON: "private"}}
	screen.SetSize(24, 20)
	v.Update(m)
	v.app.QueueUpdateDraw(func() {
		v.width = 24
		v.render()
		v.nodes["page"].SetExpanded(true)
		v.nodes["hidden"].SetExpanded(true)
	})
	click := func(label string) {
		t.Helper()
		found := false
		v.app.QueueUpdateDraw(func() {
			cells, width, height := screen.GetContents()
			for y := range height {
				var row strings.Builder
				for _, cell := range cells[y*width : (y+1)*width] {
					if len(cell.Runes) > 0 {
						row.WriteRune(cell.Runes[0])
					}
				}
				if strings.Contains(row.String(), label) {
					found = true
					v.tree.MouseHandler()(tview.MouseLeftClick, tcell.NewEventMouse(9, y, tcell.Button1, tcell.ModNone), func(tview.Primitive) {})
					return
				}
			}
		})
		if !found {
			t.Fatalf("missing control %q", label)
		}
	}
	click("▶ JSON")
	click("▼ JSON")
	if got := screen.GetClipboardData(); len(got) != 0 {
		t.Fatalf("unexpected clipboard write: %q", got)
	}
	click("[ Copy curl ]")
	if got := string(screen.GetClipboardData()); got != safe.Command {
		t.Fatalf("curl = %q", got)
	}
	click("[ Copy JSON ]")
	if got := string(screen.GetClipboardData()); got != safe.JSON {
		t.Fatalf("JSON = %q", got)
	}
	v.app.QueueUpdate(func() {
		if len(v.nodes["hidden"].GetChildren()) != 0 {
			t.Error("redacted attempt has controls")
		}
	})
}
