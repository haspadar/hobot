package discoveryui

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func startTestView(t *testing.T) (*View, tcell.SimulationScreen) {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	v := New(func() {}, false)
	v.Update(Model{Proxies: Block{Label: "Proxies", Details: []string{"west"}}, Headers: Block{Label: "Headers", Details: []string{"User-Agent: fixture"}}})
	if err := v.Start(screen); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(v.Close)
	return v, screen
}
func waitTestEvent(t *testing.T, events <-chan struct{}) {
	t.Helper()
	select {
	case <-events:
	case <-time.After(3 * time.Second):
		t.Fatal("widget event not handled")
	}
}
func onSelect(v *View) <-chan struct{} {
	events := make(chan struct{}, 8)
	v.app.QueueUpdate(func() { v.tree.SetSelectedFunc(func(n *tview.TreeNode) { v.toggle(n); events <- struct{}{} }) })
	return events
}
func TestIndependentExpansionSurvivesUpdates(t *testing.T) {
	v, s := startTestView(t)
	selected := onSelect(v)
	s.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitTestEvent(t, selected)
	m := v.snapshot()
	m.Headers.Label = "Headers ready"
	m.Total = 1
	m.Attempts = []Block{{ID: "1", Label: "plain"}}
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdate(func() {
		if !v.proxies.IsExpanded() || v.headers.IsExpanded() || v.tree.GetCurrentNode() != v.proxies {
			t.Error("update changed expansion or focus")
		}
	})
}
func TestNativeMouseTogglesOnlyClickedBlock(t *testing.T) {
	v, s := startTestView(t)
	selected := onSelect(v)
	// Proxies is the first visible row of the native TreeView.
	if err := s.PostEvent(tcell.NewEventMouse(2, 0, tcell.Button1, tcell.ModNone)); err != nil {
		t.Fatal(err)
	}
	if err := s.PostEvent(tcell.NewEventMouse(2, 0, tcell.ButtonNone, tcell.ModNone)); err != nil {
		t.Fatal(err)
	}
	waitTestEvent(t, selected)
	v.app.QueueUpdate(func() {
		if !v.proxies.IsExpanded() || v.headers.IsExpanded() {
			t.Error("mouse did not toggle only proxies")
		}
	})
}
func TestFollowDoesNotOverrideManualFocus(t *testing.T) {
	v, s := startTestView(t)
	m := v.snapshot()
	m.Total = 150
	for i := range 120 {
		m.Attempts = append(m.Attempts, Block{ID: fmt.Sprint(i), Label: "plain"})
	}
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdate(func() {
		if v.tree.GetCurrentNode() != v.nodes["119"] {
			t.Error("active attempt was not followed")
		}
	})
	selected := onSelect(v)
	s.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitTestEvent(t, selected)
	v.app.QueueUpdate(func() { v.tree.SetCurrentNode(v.headers) })
	m.Attempts = append(append([]Block(nil), m.Attempts...), Block{ID: "last", Label: "browser"})
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdate(func() {
		if v.tree.GetCurrentNode() != v.headers {
			t.Error("new attempt stole manual focus")
		}
	})
}
func TestCompletedReportRemainsClickable(t *testing.T) {
	v, s := startTestView(t)
	m := v.snapshot()
	m.Completed = true
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	selected := onSelect(v)
	s.InjectKey(tcell.KeyEnter, 0, tcell.ModNone)
	waitTestEvent(t, selected)
	v.app.QueueUpdate(func() {
		if !v.proxies.IsExpanded() {
			t.Error("completed tree is not interactive")
		}
	})
	s.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	done := make(chan struct{})
	go func() { _ = v.Wait(); close(done) }()
	waitTestEvent(t, done)
}
func TestMarkupIsEscaped(t *testing.T) {
	v, _ := startTestView(t)
	m := v.snapshot()
	m.Proxies = Block{Label: "[red]west", Details: []string{"[blue]pear"}}
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdate(func() {
		if v.proxies.GetText() != "▶ [red[]west" {
			t.Error(v.proxies.GetText())
		}
	})
}

type countedScreen struct {
	tcell.SimulationScreen
	shows atomic.Int64
}

func (s *countedScreen) Show() { s.shows.Add(1); s.SimulationScreen.Show() }
func TestCompletedScreenStopsIdleRedraws(t *testing.T) {
	s := &countedScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}
	v := New(func() {}, false)
	v.Update(Model{Completed: true})
	if err := v.Start(s); err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	v.app.QueueUpdateDraw(v.render)
	time.Sleep(150 * time.Millisecond)
	before := s.shows.Load()
	time.Sleep(250 * time.Millisecond)
	if got := s.shows.Load(); got != before {
		t.Fatalf("idle draws: %d -> %d", before, got)
	}
}
func TestScreenFailureJoinsSession(t *testing.T) {
	v, s := startTestView(t)
	if err := s.PostEvent(tcell.NewEventError(fmt.Errorf("terminal lost"))); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = v.Wait(); close(done) }()
	waitTestEvent(t, done)
}

func TestWheelViewportSurvivesProgress(t *testing.T) {
	v, s := startTestView(t)
	m := v.snapshot()
	m.Total = 120
	for i := range 120 {
		m.Attempts = append(m.Attempts, Block{ID: fmt.Sprint(i), Label: fmt.Sprintf("attempt %d", i)})
	}
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	moved := make(chan struct{}, 30)
	v.app.QueueUpdate(func() { v.tree.SetChangedFunc(func(*tview.TreeNode) { moved <- struct{}{} }) })
	var before int
	v.app.QueueUpdate(func() { before = v.tree.GetScrollOffset() })
	for range 25 {
		if err := s.PostEvent(tcell.NewEventMouse(2, 2, tcell.WheelUp, tcell.ModNone)); err != nil {
			t.Fatal(err)
		}
		select {
		case <-moved:
		case <-time.After(3 * time.Second):
			t.Fatal("wheel not handled")
		}
	}
	var offset int
	var focused *tview.TreeNode
	v.app.QueueUpdate(func() {
		offset = v.tree.GetScrollOffset()
		focused = v.tree.GetCurrentNode()
		if offset >= before || focused == v.nodes["119"] {
			t.Error("wheel did not navigate away from active attempt")
		}
	})
	m.Attempts = append(append([]Block(nil), m.Attempts...), Block{ID: "new", Label: "next"})
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdate(func() {
		if got := v.tree.GetScrollOffset(); got != offset || v.tree.GetCurrentNode() != focused {
			t.Errorf("progress reset scroll/focus: %d -> %d", offset, got)
		}
	})
}

func TestImmediateCommandsAreStableSiblings(t *testing.T) {
	v, _ := startTestView(t)
	m := v.snapshot()
	m.Total = 3
	m.Attempts = []Block{{ID: "1", Ordinal: 1, Method: "plain", Verdict: "200 Matched", Tone: Good, Details: []string{"proxy:private-route"}, Command: "hobot fetch --replay 0123456789abcdef01234567"}}
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	var command *tview.TreeNode
	v.app.QueueUpdate(func() {
		children := v.attempts.GetChildren()
		if len(children) != 2 {
			t.Fatalf("attempt/command siblings missing: %d", len(children))
		}
		command = children[1]
		if v.nodes["1"].IsExpanded() || command.GetText() != "  #1  hobot fetch --replay 0123456789abcdef01234567" {
			t.Error("command hidden behind details", command.GetText())
		}
		if len(v.root.GetChildren()) != 3 {
			t.Error("duplicating Commands branch")
		}
		v.tree.SetCurrentNode(command)
		v.following = false
	})
	m.Attempts = append(append([]Block(nil), m.Attempts...), Block{ID: "2", Ordinal: 2, Method: "browser", Verdict: "running"})
	v.Update(m)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdateDraw(v.render)
	v.app.QueueUpdate(func() {
		children := v.attempts.GetChildren()
		if len(children) != 3 || children[1] != command || children[2] != v.nodes["2"] || v.tree.GetCurrentNode() != command {
			t.Error("command ordering, identity or selection changed")
		}
	})
}
