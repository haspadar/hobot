package htmlextract

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

// renderWriter bounds the serializer's output before retaining it. Render uses a
// buffered writer, so byte work also checks cancellation during long text writes.
type renderWriter struct {
	ctx    context.Context
	doc    *Document
	budget *budget
	text   strings.Builder
}

func (w *renderWriter) Write(p []byte) (int, error) {
	if err := w.doc.spend(w.ctx, 1+len(p)/64); err != nil {
		return 0, err
	}
	if err := w.budget.add(len(p)); err != nil {
		return 0, err
	}
	return w.text.Write(p)
}

func (d *Document) innerHTML(ctx context.Context, node *html.Node, b *budget) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if node.Type != html.ElementNode {
		return "", fmt.Errorf("inner_html requires a selected element")
	}
	if err := b.add(2); err != nil {
		return "", err
	}
	w := &renderWriter{ctx: ctx, doc: d, budget: b}
	literalText, err := d.rawTextParent(ctx, node)
	if err != nil {
		return "", err
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		// Charge every visited node, including nodes producing little or no output.
		stack := []*html.Node{child}
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if err := d.tick(ctx); err != nil {
				return "", err
			}
			for c := n.LastChild; c != nil; c = c.PrevSibling {
				stack = append(stack, c)
			}
		}
		rendered := child
		if child.Type == html.TextNode && literalText {
			// Render(text) lacks its parent's raw-text context. A local node copy
			// preserves Render's literal-text behavior without changing the DOM.
			literal := *child
			literal.Type = html.RawNode
			rendered = &literal
		}
		if err := html.Render(w, rendered); err != nil {
			return "", err
		}
	}
	return w.text.String(), nil
}

// Match x/net/html's child-text rendering rules, including its noscript policy.
// Foreign elements with the same names still require ordinary escaping.
func (d *Document) rawTextParent(ctx context.Context, node *html.Node) (bool, error) {
	if node.Type != html.ElementNode || node.Namespace != "" {
		return false, nil
	}
	switch node.Data {
	case "iframe", "noembed", "noframes", "noscript", "plaintext", "script", "style", "xmp":
		// x/net/html also checks all foreign namespace transitions: foster
		// parenting can otherwise change a raw-text node's meaning on reparse.
		for child, parent := node, node.Parent; parent != nil; child, parent = parent, parent.Parent {
			if err := d.tick(ctx); err != nil {
				return false, err
			}
			if parent.Namespace != "" && parent.Namespace != child.Namespace && !htmlIntegrationPoint(parent) {
				return false, nil
			}
		}
		return true, nil
	default:
		return false, nil
	}
}

func htmlIntegrationPoint(node *html.Node) bool {
	if node.Type != html.ElementNode {
		return false
	}
	if node.Namespace == "svg" {
		return node.Data == "desc" || node.Data == "foreignObject" || node.Data == "title"
	}
	if node.Namespace == "math" && node.Data == "annotation-xml" {
		for _, attr := range node.Attr {
			if attr.Key == "encoding" && (strings.EqualFold(attr.Val, "text/html") || strings.EqualFold(attr.Val, "application/xhtml+xml")) {
				return true
			}
		}
	}
	return false
}
