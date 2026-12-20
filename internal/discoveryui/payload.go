package discoveryui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (v *View) copyPayload(n *tview.TreeNode, key rune) {
	block := v.blocks[n]
	if v.screen == nil || block.Command == "" {
		return
	}
	value := block.Command
	if key == 'j' {
		value = block.JSON
	}
	if value != "" {
		v.screen.SetClipboard([]byte(value))
	}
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
	var buttons, folds []*tview.TreeNode
	for _, item := range []struct {
		label, text string
		key         rune
	}{{"curl", block.Command, 'c'}, {"JSON", prettyJSON(block.JSON), 'j'}} {
		if item.text == "" {
			continue
		}
		button := tview.NewTreeNode("[ Copy " + item.label + " ]").SetTextStyle(tcell.StyleDefault.Bold(true)).SetSelectedTextStyle(tcell.StyleDefault.Reverse(true))
		key := item.key
		button.SetSelectedFunc(func() { v.copyPayload(button, key) })
		v.blocks[button] = block
		buttons = append(buttons, button)

		fold := v.branch(item.label, expanded[item.label])
		v.blocks[fold] = block
		fold.SetChildren(v.detailLines(block, item.text, 10))
		folds = append(folds, fold)
	}
	return append(buttons, folds...)
}
