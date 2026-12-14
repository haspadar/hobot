package htmlextract

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/antchfx/xpath"
	"golang.org/x/net/html"
)

// The engine's synchronous navigator API has no error return. A private sentinel
// unwinds it immediately on cancellation/budget exhaustion, without a worker leak.
type xpathAbort struct{ err error }

type xpathNavigator struct {
	document    *Document
	ctx         context.Context
	scope, node *html.Node
	attr        int
}

func (n *xpathNavigator) tick() {
	if err := n.document.tick(n.ctx); err != nil {
		panic(xpathAbort{err})
	}
}
func (n *xpathNavigator) NodeType() xpath.NodeType {
	n.tick()
	if n.attr >= 0 {
		return xpath.AttributeNode
	}
	switch n.node.Type {
	case html.DocumentNode:
		return xpath.RootNode
	case html.ElementNode:
		return xpath.ElementNode
	case html.TextNode:
		return xpath.TextNode
	default:
		return xpath.CommentNode
	}
}
func (n *xpathNavigator) LocalName() string {
	n.tick()
	if n.attr >= 0 {
		return n.node.Attr[n.attr].Key
	}
	if n.node.Type == html.ElementNode {
		return n.node.Data
	}
	return ""
}
func (n *xpathNavigator) Prefix() string { n.tick(); return "" }
func (n *xpathNavigator) Value() string {
	n.tick()
	if n.attr >= 0 {
		return n.stringValue(n.node.Attr[n.attr].Val)
	}
	if n.node.Type == html.TextNode || n.node.Type == html.CommentNode {
		return n.stringValue(n.node.Data)
	}
	// XPath string-value includes every descendant text node, without extraction's
	// whitespace normalization or script/style/template exclusion.
	var value strings.Builder
	stack := []*html.Node{n.node}
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n.tick()
		if node.Type == html.TextNode {
			value.WriteString(n.stringValue(node.Data))
		}
		for child := node.LastChild; child != nil; child = child.PrevSibling {
			n.tick()
			stack = append(stack, child)
		}
	}
	return value.String()
}

// Charge long string reads as well as navigation: otherwise a large text node
// inside a repeated predicate could consume unbounded CPU per navigation unit.
func (n *xpathNavigator) stringValue(value string) string {
	if err := n.document.spend(n.ctx, 1+len(value)/64); err != nil {
		panic(xpathAbort{err})
	}
	return value
}

func (n *xpathNavigator) Copy() xpath.NodeNavigator { n.tick(); copy := *n; return &copy }
func (n *xpathNavigator) MoveToRoot()               { n.tick(); n.node = n.scope; n.attr = -1 }
func (n *xpathNavigator) MoveToParent() bool {
	n.tick()
	if n.attr >= 0 {
		n.attr = -1
		return true
	}
	if n.node == n.scope || n.node.Parent == nil {
		return false
	}
	n.node = n.node.Parent
	return true
}
func (n *xpathNavigator) MoveToNextAttribute() bool {
	n.tick()
	if n.node.Type != html.ElementNode || n.attr+1 >= len(n.node.Attr) {
		return false
	}
	n.attr++
	return true
}
func (n *xpathNavigator) MoveToChild() bool {
	n.tick()
	if n.attr >= 0 || n.node.FirstChild == nil {
		return false
	}
	return n.moveVisible(n.node.FirstChild, true)
}
func (n *xpathNavigator) MoveToFirst() bool {
	n.tick()
	if n.attr >= 0 || n.node == n.scope || n.node.Parent == nil {
		return false
	}
	return n.moveVisible(n.node.Parent.FirstChild, true)
}
func (n *xpathNavigator) MoveToNext() bool {
	n.tick()
	if n.attr >= 0 || n.node == n.scope || n.node.NextSibling == nil {
		return false
	}
	return n.moveVisible(n.node.NextSibling, true)
}
func (n *xpathNavigator) MoveToPrevious() bool {
	n.tick()
	if n.attr >= 0 || n.node == n.scope || n.node.PrevSibling == nil {
		return false
	}
	return n.moveVisible(n.node.PrevSibling, false)
}

// HTML doctypes are not nodes in XPath's data model.
func (n *xpathNavigator) moveVisible(candidate *html.Node, forward bool) bool {
	for candidate != nil {
		n.tick()
		if candidate.Type == html.ElementNode || candidate.Type == html.TextNode || candidate.Type == html.CommentNode {
			n.node = candidate
			return true
		}
		if forward {
			candidate = candidate.NextSibling
		} else {
			candidate = candidate.PrevSibling
		}
	}
	return false
}

func (n *xpathNavigator) MoveTo(other xpath.NodeNavigator) bool {
	n.tick()
	target, ok := other.(*xpathNavigator)
	if !ok || target.document != n.document || target.scope != n.scope {
		return false
	}
	n.node, n.attr = target.node, target.attr
	return true
}

func (d *Document) selectXPath(ctx context.Context, scope *html.Node, c *compiled) (nodes []*html.Node, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			nodes = nil
			if abort, ok := recovered.(xpathAbort); ok {
				err = abort.err
			} else {
				err = fmt.Errorf("xpath evaluation failed: %v", recovered)
			}
		}
	}()
	navigator := &xpathNavigator{document: d, ctx: ctx, scope: scope, node: scope, attr: -1}
	selected, ok := c.xpath.Evaluate(navigator).(*xpath.NodeIterator)
	if !ok {
		return nil, fmt.Errorf("xpath must select elements")
	}
	seen := make(map[*html.Node]bool)
	for selected.MoveNext() {
		current, ok := selected.Current().(*xpathNavigator)
		if !ok || current.attr >= 0 || current.node.Type != html.ElementNode {
			return nil, fmt.Errorf("xpath must select elements")
		}
		if !seen[current.node] {
			nodes = append(nodes, current.node)
			seen[current.node] = true
		}
	}
	// Reverse axes have reverse proximity positions but results follow DOM order.
	slices.SortFunc(nodes, func(a, b *html.Node) int { navigator.tick(); return d.order[a] - d.order[b] })
	return nodes, nil
}
