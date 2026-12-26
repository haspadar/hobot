// Package discoveryui presents safe discovery snapshots using standard tview widgets.
// It has no dependency on diagnostic operations, transports or replay storage.
package discoveryui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rivo/uniseg"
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
	SolverAttempt, SolverTotal int
	Started                    time.Time
	Tone                       Tone
	ID, Label                  string
	Method, Verdict            string
	Route                      string
	JSON                       string
	Ordinal                    int
	Elapsed                    time.Duration
	Preview                    []string
	Details                    []string
}
type Model struct {
	Skip             func()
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
	skipButton                       *tview.Button
	skipDisplayed                    func()
	footer                           *tview.Flex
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
	summaries                        map[*tview.TreeNode]bool
	width                            int
	renderedWidth                    int
	screen                           tcell.Screen
}

func New(cancel func(), color bool) *View {
	v := &View{summaries: make(map[*tview.TreeNode]bool), app: tview.NewApplication(), tree: tview.NewTreeView(), hint: tview.NewTextView(), nodes: make(map[string]*tview.TreeNode), labels: make(map[*tview.TreeNode]string), ready: make(chan struct{}), session: newSession(), cancel: cancel, color: color, following: true, blocks: make(map[*tview.TreeNode]Block)}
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

	v.skipButton = tview.NewButton("Skip (s)").SetSelectedFunc(v.skipCurrent)
	v.skipButton.SetStyle(tcell.StyleDefault.Reverse(true).Bold(true))
	v.skipButton.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if action == tview.MouseLeftDoubleClick {
			action = tview.MouseLeftClick
		}
		return action, event
	})
	if !color {
		v.skipButton.SetStyle(tcell.StyleDefault.Reverse(true)).SetActivatedStyle(tcell.StyleDefault.Bold(true))
	}
	v.footer = tview.NewFlex().AddItem(v.hint, 0, 1, false)
	v.footer.SetBackgroundColor(tcell.ColorDefault)
	layout := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(v.tree, 0, 1, true).AddItem(v.footer, 1, 0, false)
	layout.SetBackgroundColor(tcell.ColorDefault)
	v.app.SetRoot(layout, true).EnableMouse(true).SetInputCapture(v.input)
	first := true
	v.app.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		v.screen = screen
		w, height := screen.Size()
		if w != v.width {
			v.width = w
			v.session.notify()
		}
		if first {
			v.render()
			first = false
			close(v.ready)
		}
		// GetRowCount reflects the previous draw. Count expanded nodes now so
		// the controls follow new attempts and folds in the same frame.
		rows := 0
		v.root.Walk(func(node, parent *tview.TreeNode) bool {
			if parent != nil {
				rows++
			}
			return node.IsExpanded() && rows < height
		})
		layout.ResizeItem(v.tree, max(0, min(rows, height-1)), 0)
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
	label := v.labels[n]
	if v.summaries[n] {
		label = SummaryLabel(label, max(0, v.width-6))
	}
	text := marker + tview.Escape(label)
	if v.color {
		text = strings.Replace(text, "  j JSON", "[::d]  j JSON[::D]", 1)
	}
	n.SetText(text)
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

func (v *View) skipCurrent() {
	if skip := v.skipDisplayed; skip != nil {
		v.skipDisplayed = nil
		v.app.SetFocus(v.tree)
		skip()
	}
}

func (v *View) input(event *tcell.EventKey) *tcell.EventKey {
	m := v.snapshot()
	if event.Rune() == 's' {
		v.skipCurrent()
		return nil
	}
	if event.Rune() == 'j' {
		v.copyPayload(v.tree.GetCurrentNode())
		return nil
	}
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
	old, exists := v.blocks[n]
	if exists && v.renderedWidth == v.width && old.Label == block.Label && old.Tone == block.Tone && old.JSON == block.JSON && slices.Equal(old.Details, block.Details) && slices.Equal(old.Preview, block.Preview) {
		return
	}
	if len(block.Preview) > 0 && (!exists || len(old.Preview) == 0) {
		n.SetExpanded(true)
	}
	selectedSummary := ""
	if current := v.tree.GetCurrentNode(); v.summaries[current] {
		selectedSummary = v.labels[current]
	}
	expanded := v.clearDetails(n)
	v.blocks[n] = block
	color := tcell.ColorDefault
	if v.color {
		switch block.Tone {
		case Neutral:
			if !block.Started.IsZero() {
				color = tcell.ColorAqua
			}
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
	if block.JSON != "" && uniseg.StringWidth(block.Label)+8 <= v.width-6 {
		hint := "  j JSON"

		v.labels[n] += hint
	}
	v.mark(n)
	var children []*tview.TreeNode
	if block.JSON != "" {
		children = v.payloadControls(block, expanded)
	}
	for _, text := range block.Preview {
		fold := v.branch(text, expanded[text])
		v.summaries[fold] = true
		v.mark(fold)
		fold.SetChildren(v.detailLines(Block{}, text, 10))
		if selectedSummary == text {
			v.tree.SetCurrentNode(fold)
		}
		children = append(children, fold)
	}
	for _, detail := range block.Details {
		children = append(children, v.detailLines(block, detail, 8)...)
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
			block.Label = AttemptLabel(block, m.Total, width)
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
	}
	v.renderedWidth = v.width
	v.renderStatus()
}

func (v *View) renderStatus() {
	m := v.snapshot()
	active := m.Skip != nil && !m.Completed
	v.skipDisplayed = m.Skip
	if active && v.footer.GetItemCount() == 1 {
		v.footer.Clear().AddItem(v.skipButton, 12, 0, false).AddItem(v.hint, 0, 1, false)
	} else if !active && v.footer.GetItemCount() > 1 {
		v.footer.RemoveItem(v.skipButton)
	}

	if len(m.Attempts) > 0 && !m.Completed {
		b := m.Attempts[len(m.Attempts)-1]
		if !b.Started.IsZero() {
			b.Elapsed = time.Since(b.Started)
			if n := v.nodes[b.ID]; n != nil {
				_, _, width, _ := v.tree.GetInnerRect()
				v.labels[n] = AttemptLabel(b, m.Total, width)
				v.mark(n)
			}
		}
	}
	style := tcell.StyleDefault
	if v.color {
		style = style.Dim(true)
	}
	hint := "Ctrl+C stop"
	if !m.Started.IsZero() && v.width >= 38 {
		hint = fmt.Sprintf("Total %.1fs · Ctrl+C stop", time.Since(m.Started).Seconds())
	}
	v.hint.SetTextStyle(style).SetWrap(false).SetText(" " + hint)
}

// AttemptLabel is shared by the live tree and its permanent terminal report.
func AttemptLabel(b Block, total, width int) string {
	digits := max(2, len(fmt.Sprint(total)))
	if width < 78+2*(digits-2) {
		switch b.Method {
		case "Chromium headless":
			b.Method = "Headless"
		case "Chromium headed":
			b.Method = "Headed"
		case "HTTP + Solver":
			b.Method = "HTTP+Solver"
		case "TLS + Solver":
			b.Method = "TLS+Solver"
		}
	}
	if width < 40 {
		switch b.Method {
		case "HTTP+Solver":
			b.Method = "HTTP+S"
		case "TLS+Solver":
			b.Method = "TLS+S"
		}
	}
	if !b.Started.IsZero() {
		method := b.Method
		if method == "TLS profile" {
			method = "TLS"
		}
		progress := "running"
		if b.SolverTotal > 0 {
			progress = fmt.Sprintf("%d/%d", b.SolverAttempt, b.SolverTotal)
		}
		if width < 40 {
			if progress == "running" {
				progress = "run"
			}
			if method == "Chromium" {
				method = "Chr"
			}
			suffix := fmt.Sprintf("%s %.1fs", progress, b.Elapsed.Seconds())
			available := max(0, width-6)
			if uniseg.StringWidth(suffix)+2 > available {
				return attemptCell(suffix, available)
			}
			return strings.TrimRight(attemptCell(method, available-uniseg.StringWidth(suffix)-1), " ") + " " + suffix
		}
		if b.SolverTotal > 0 && width >= 56 {
			progress = "try " + progress
		}
		b.Verdict = progress
	}
	available := max(0, width-6)
	// Leave room for the optional JSON hint without changing columns per row.
	if width >= 90+2*(digits-2) {
		available -= 8
	}
	elapsed := fmt.Sprintf("%5.1fs", b.Elapsed.Seconds())
	timeWidth := uniseg.StringWidth(elapsed)
	if width >= 56 {
		gap, methodWidth := " ", 11
		if width >= 78+2*(digits-2) {
			gap, methodWidth = "  ", 17
		}
		prefix := ""
		if width >= 62+2*(digits-2) {
			prefix = fmt.Sprintf("%*d/%-*d%s", digits, b.Ordinal, digits, total, gap)
		}
		prefix += attemptCell(b.Method, methodWidth) + gap
		// Cap the table once route and verdict fit; extra terminal space should
		// not pull the timer away from the result.
		available = min(available, uniseg.StringWidth(prefix)+27+len(gap)+25+1+6)
		remaining := available - uniseg.StringWidth(prefix) - len(gap) - 1 - 6
		routeWidth := max(0, min(27, remaining-21))
		verdictWidth := max(0, remaining-routeWidth-(timeWidth-6))
		return prefix + attemptCell(b.Route, routeWidth) + gap + attemptCell(b.Verdict, verdictWidth) + " " + elapsed
	}
	if width >= 40 {
		status, _, _ := strings.Cut(b.Verdict, " ")
		prefix := attemptCell(status, 7) + " " + attemptCell(b.Method, 11) + " "
		routeWidth := max(0, available-uniseg.StringWidth(prefix)-1-timeWidth)
		return prefix + attemptCell(b.Route, routeWidth) + " " + elapsed
	}
	// Status comes first when the tree indentation consumes most of the width.
	status, verdict, _ := strings.Cut(b.Verdict, " ")
	method := b.Method
	if method == "TLS profile" {
		method = "TLS"
	}
	label := status + " " + method
	if verdict != "" && uniseg.StringWidth(label)+1+uniseg.StringWidth(verdict) <= available {
		label += " " + verdict
	}
	if uniseg.StringWidth(label)+1+timeWidth <= available {
		label += " " + elapsed
	}
	return strings.TrimRight(attemptCell(label, available), " ")
}

// attemptCell pads or truncates safe plain text by terminal cells, preserving
// grapheme clusters such as combining marks, wide characters and emoji.
func attemptCell(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if size := uniseg.StringWidth(text); size <= width {
		return text + strings.Repeat(" ", width-size)
	}
	var out strings.Builder
	used := 0
	clusters := uniseg.NewGraphemes(text)
	for clusters.Next() {
		if used+clusters.Width() > width-1 {
			break
		}
		out.WriteString(clusters.Str())
		used += clusters.Width()
	}
	out.WriteString("…")
	out.WriteString(strings.Repeat(" ", width-used-1))
	return out.String()
}

func prettyJSON(value string) string {
	var out bytes.Buffer
	if json.Indent(&out, []byte(value), "", "  ") != nil {
		return value
	}
	return out.String()
}

// SummaryLabel shortens one safe value using terminal cells and intact graphemes.
func SummaryLabel(text string, width int) string {
	return strings.TrimRight(attemptCell(text, width), " ")
}
