package discoveryui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (v *View) copyPayload(n *tview.TreeNode) {
	block := v.blocks[n]
	if v.screen == nil || block.JSON == "" {
		return
	}
	v.screen.SetClipboard([]byte(block.JSON))
}

// Rewrapping replaces descendants. Remember folds and return focus
// to the owning attempt if the selected line is being replaced.
func (v *View) clearDetails(n *tview.TreeNode) map[string]bool {
	expanded := make(map[string]bool)
	for _, child := range n.GetChildren() {
		if label, ok := v.labels[child]; ok {
			expanded[label] = child.IsExpanded()
			delete(v.labels, child)
		}
		child.Walk(func(line, _ *tview.TreeNode) bool {
			if line == v.tree.GetCurrentNode() {
				v.tree.SetCurrentNode(n)
			}
			delete(v.blocks, line)
			delete(v.summaries, line)
			return true
		})
	}
	return expanded
}

func (v *View) detailLines(block Block, text string, indent int) []*tview.TreeNode {
	var lines []*tview.TreeNode
	for _, line := range tview.WordWrap(tview.Escape(text), max(1, v.width-indent)) {
		child := tview.NewTreeNode(line).SetTextStyle(tcell.StyleDefault).SetSelectedTextStyle(tcell.StyleDefault.Reverse(true))
		v.blocks[child] = block
		lines = append(lines, child)
	}
	return lines
}

func (v *View) payloadControls(block Block, expanded map[string]bool) []*tview.TreeNode {
	button := tview.NewTreeNode("[ Copy JSON ]").SetTextStyle(tcell.StyleDefault.Bold(true)).SetSelectedTextStyle(tcell.StyleDefault.Reverse(true))
	button.SetSelectedFunc(func() { v.copyPayload(button) })
	v.blocks[button] = block
	fold := v.branch("JSON", expanded["JSON"])
	v.blocks[fold] = block
	fold.SetChildren(v.detailLines(block, prettyJSON(block.JSON), 10))
	return []*tview.TreeNode{button, fold}
}
