// Package discoveryui presents safe discovery snapshots using standard tview widgets.
// It has no dependency on diagnostic operations, transports or replay storage.
package discoveryui

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// Tone is a semantic verdict, independent of terminal colors.
type Tone uint8

const (
	Neutral Tone = iota
	Good
	Warning
	Bad
)

// Block contains safe presentation data. IDs remain stable during a run.
type Block struct {
	Started         time.Time
	Tone            Tone
	ID, Label       string
	Method, Verdict string
	Command, Notice string
	Ordinal         int
	Elapsed         time.Duration
	Details         []string
}
type Model struct {
	Proxies, Headers Block
	Attempts         []Block
	Total            int
	Activity         string
	Started          time.Time
	Completed, Exit  bool
	Summary          string
}

// View owns the application, its widgets and all terminal resources. Producers
// replace immutable snapshots; only the application event loop touches widgets.
type View struct {
	app                              *tview.Application
	tree                             *tview.TreeView
	hint                             *tview.TextView
	root, proxies, headers, attempts *tview.TreeNode
	nodes                            map[string]*tview.TreeNode
	labels                           map[*tview.TreeNode]string
	mu                               sync.Mutex
	model                            Model
	ready                            chan struct{}
	session                          *session
	cancel                           func()
	color                            bool
	following                        bool
	blocks                           map[*tview.TreeNode]Block
	width                            int
}

func New(cancel func(), color bool) *View {
	v := &View{app: tview.NewApplication(), tree: tview.NewTreeView(), hint: tview.NewTextView(), nodes: make(map[string]*tview.TreeNode), labels: make(map[*tview.TreeNode]string), ready: make(chan struct{}), session: newSession(), cancel: cancel, color: color, following: true, blocks: make(map[*tview.TreeNode]Block)}
	v.root = tview.NewTreeNode("hobot discover").SetSelectable(false)
	v.proxies = v.branch("Proxies  pending", false)
	v.headers = v.branch("Headers  pending", false)
	v.attempts = v.branch("Attempts", true)
	v.root.SetChildren([]*tview.TreeNode{v.proxies, v.headers, v.attempts})
	v.tree.SetRoot(v.root).SetTopLevel(1).SetCurrentNode(v.proxies).SetGraphics(false)
	v.tree.SetSelectedFunc(v.toggle)
	v.tree.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if action == tview.MouseLeftDoubleClick {
			action = tview.MouseLeftClick
		}
		if action == tview.MouseLeftClick || action == tview.MouseScrollUp || action == tview.MouseScrollDown {
			v.following = false
		}
		// TreeView's free wheel scroll snaps back to its selected row on the
		// next Draw. Native Move keeps selection and viewport consistent,
		// using the same navigation as arrows without custom hit testing.
		if action == tview.MouseScrollUp || action == tview.MouseScrollDown {
			step := 1
			if action == tview.MouseScrollUp {
				step = -1
			}
			v.tree.Move(step)
			v.session.notify()
			return action, nil
		}
		return action, event
	})
	v.tree.SetBackgroundColor(tcell.ColorDefault)
	v.hint.SetBackgroundColor(tcell.ColorDefault)
	v.hint.SetTextColor(tcell.ColorDefault)

	layout := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(v.tree, 0, 1, true).AddItem(v.hint, 2, 0, false)
	layout.SetBackgroundColor(tcell.ColorDefault)
	v.app.SetRoot(layout, true).EnableMouse(true).SetInputCapture(v.input)
	first := true
	v.app.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		w, _ := screen.Size()
		if w != v.width {
			v.width = w
			v.session.notify()
		}
		if first {
			v.render()
			first = false
			close(v.ready)
		}
		return false
	})
	return v
}

func (v *View) branch(label string, expanded bool) *tview.TreeNode {
	n := tview.NewTreeNode("").SetExpanded(expanded).SetTextStyle(tcell.StyleDefault).SetSelectedTextStyle(tcell.StyleDefault.Reverse(true))
	v.labels[n] = label
	v.mark(n)
	return n
}
func (v *View) mark(n *tview.TreeNode) {
	marker := "▶ "
	if n.IsExpanded() {
		marker = "▼ "
	}
	n.SetText(marker + tview.Escape(v.labels[n]))
}
func (v *View) toggle(n *tview.TreeNode) {
	if _, ok := v.labels[n]; !ok {
		return
	}
	n.SetExpanded(!n.IsExpanded())
	v.mark(n)
}
func (v *View) snapshot() Model { v.mu.Lock(); defer v.mu.Unlock(); return v.model }

// Update transfers ownership of model slices to the view. Callers must not mutate them.
func (v *View) Update(model Model) { v.mu.Lock(); v.model = model; v.mu.Unlock(); v.session.notify() }

func (v *View) input(event *tcell.EventKey) *tcell.EventKey {
	m := v.snapshot()
	if event.Key() != tcell.KeyCtrlC && event.Rune() != 0 {
		v.following = false
	}
	switch event.Key() {
	case tcell.KeyDown, tcell.KeyUp, tcell.KeyLeft, tcell.KeyRight, tcell.KeyPgDn, tcell.KeyPgUp, tcell.KeyHome, tcell.KeyEnd, tcell.KeyEnter:
		v.following = false
	}
	if event.Key() == tcell.KeyCtrlC {
		v.cancel()
		if m.Completed {
			v.RequestClose()
		}
		return nil
	}
	if m.Completed && (m.Exit || event.Key() == tcell.KeyEscape || event.Rune() == 'q') {
		v.RequestClose()
		return nil
	}
	if event.Rune() == 'd' || event.Rune() == 'D' {
		expand := !v.proxies.IsExpanded()
		for n := range v.labels {
			n.SetExpanded(expand)
			v.mark(n)
		}
		return nil
	}
	return event
}

func (v *View) details(n *tview.TreeNode, block Block) {
	old := v.blocks[n]
	if old.Label == block.Label && old.Tone == block.Tone && slices.Equal(old.Details, block.Details) {
		return
	}
	v.blocks[n] = block
	color := tcell.ColorDefault
	if v.color {
		switch block.Tone {
		case Good:
			color = tcell.ColorGreen
		case Warning:
			color = tcell.ColorYellow
		case Bad:
			color = tcell.ColorRed
		}
	}
	n.SetTextStyle(tcell.StyleDefault.Foreground(color))
	v.labels[n] = block.Label
	v.mark(n)
	children := make([]*tview.TreeNode, 0, len(block.Details))
	for _, line := range block.Details {
		children = append(children, tview.NewTreeNode(tview.Escape(line)).SetSelectable(false).SetTextStyle(tcell.StyleDefault))
	}
	n.SetChildren(children)
}
func (v *View) render() {
	m := v.snapshot()
	v.details(v.proxies, m.Proxies)
	v.details(v.headers, m.Headers)
	v.labels[v.attempts] = fmt.Sprintf("Attempts  %d/%d", len(m.Attempts), m.Total)
	v.mark(v.attempts)
	_, _, width, _ := v.tree.GetInnerRect()
	for _, block := range m.Attempts {
		if block.Method != "" {
			block.Label = attemptLabel(block, m.Total, width)
		}
		n := v.nodes[block.ID]
		if n == nil {
			n = v.branch(block.Label, false)
			v.nodes[block.ID] = n
			v.attempts.AddChild(n)
			if v.following && v.attempts.IsExpanded() {
				v.tree.SetCurrentNode(n)
			}
		}
		v.details(n, block)
		v.renderCommand(block, width)
	}
	v.renderStatus()
}

// A command is a sibling of its attempt so collapsed route details stay hidden.
// Stable leaves preserve native selection when updates and resizes arrive.
func (v *View) renderCommand(block Block, width int) {
	if block.Command == "" && block.Notice == "" {
		return
	}
	key := "command:" + block.ID
	leaf := v.nodes[key]
	if leaf == nil {
		leaf = tview.NewTreeNode("").SetTextStyle(tcell.StyleDefault).SetSelectedTextStyle(tcell.StyleDefault.Reverse(true))
		v.nodes[key] = leaf
		v.attempts.AddChild(leaf)
	}
	if block.Notice != "" {
		leaf.SetText(tview.Escape("  " + block.Notice))
		if v.color {
			leaf.SetTextStyle(tcell.StyleDefault.Foreground(tview.Styles.SecondaryTextColor))
		}
		return
	}
	label := fmt.Sprintf("  #%d", block.Ordinal)
	command := block.Command
	if tview.TaggedStringWidth(label+"  "+command)+4 > width {
		command = "Copy after exit"
	}
	if v.color {
		label = fmt.Sprintf("[%s::D]%s[-::-]", tview.Styles.SecondaryTextColor.String(), label)
	}
	separator := "  "
	if command == "Copy after exit" {
		separator = " "
	}
	leaf.SetText(label + separator + tview.Escape(command))
}

func hasCommands(m Model) bool {
	for _, b := range m.Attempts {
		if b.Command != "" {
			return true
		}
	}
	return false
}

func (v *View) renderStatus() {
	m := v.snapshot()
	status := m.Activity
	if len(m.Attempts) > 0 && !m.Completed {
		b := m.Attempts[len(m.Attempts)-1]
		if !b.Started.IsZero() {
			b.Elapsed = time.Since(b.Started)
			if n := v.nodes[b.ID]; n != nil {
				_, _, width, _ := v.tree.GetInnerRect()
				v.labels[n] = attemptLabel(b, m.Total, width)
				v.mark(n)
			}
		}
	}
	if !m.Started.IsZero() {
		status = fmt.Sprintf("%s  %.1fs", status, time.Since(m.Started).Seconds())
	}
	hint := "Click / Enter expand · wheel / arrows scroll · d details · Ctrl+C stop"
	if m.Completed {
		status = m.Summary
		if v.width < 45 && hasCommands(m) {
			status = "q / Esc: exit"
			hint = "Full commands on exit"
		} else {
			hint = "Completed · q / Esc exit · full commands on exit · click / Enter expand · wheel / arrows scroll · d details"
		}
	}
	v.hint.SetText(status + "\n" + hint)
}

func attemptLabel(b Block, total, width int) string {
	if width >= 75 {
		return fmt.Sprintf("%3d/%-3d %-15s %-23s %6.1fs", b.Ordinal, total, b.Method, b.Verdict, b.Elapsed.Seconds())
	}
	if width >= 45 {
		return fmt.Sprintf("%d/%d %-15s %-16s %.1fs", b.Ordinal, total, b.Method, b.Verdict, b.Elapsed.Seconds())
	}
	// At narrow widths put the status before the method. Tree indentation and
	// the branch marker consume six columns. Keep time only after the verdict.
	method := b.Method
	switch method {
	case "tls_fingerprint":
		method = "TLS"
	case "flaresolverr", "cloudflare":
		method = "solver"
	}
	status, verdict, hasStatus := strings.Cut(b.Verdict, " ")
	if !hasStatus {
		status, verdict = b.Verdict, ""
	}
	label := status + " " + method
	available := max(0, width-6)
	if verdict != "" && tview.TaggedStringWidth(label)+1+tview.TaggedStringWidth(verdict) <= available {
		label += " " + verdict
	}
	withTime := fmt.Sprintf("%s %.1fs", label, b.Elapsed.Seconds())
	if tview.TaggedStringWidth(withTime) <= available {
		return withTime
	}
	return label
}
