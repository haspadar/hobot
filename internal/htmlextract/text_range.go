package htmlextract

import (
	"context"
	"golang.org/x/net/html"
	"strings"
)

func (d *Document) rangeText(ctx context.Context, scope, start *html.Node, excluded map[*html.Node]bool, c *compiled) (string, error) {
	if len(c.stopBefore) == 0 {
		return d.textExcluding(ctx, start, excluded, c.brNewline, c.pattern != nil, c.preserveWhitespace)
	}
	stops, err := d.matchingSet(ctx, scope, c.stopBefore)
	if err != nil {
		return "", err
	}
	excluded, err = d.matchingSet(ctx, scope, c.exclude)
	if err != nil {
		return "", err
	}
	var out strings.Builder
	// The selected heading marks the start; its own subtree is not part of the range.
	for node := afterSubtree(start, scope); node != nil; {
		if err := d.tick(ctx); err != nil {
			return "", err
		}
		if stops[node] {
			break
		}
		skip := excluded[node] || node.Type == html.ElementNode && (node.Data == "script" || node.Data == "style" || node.Data == "template")
		if skip {
			node = afterSubtree(node, scope)
			continue
		}
		if node.Type == html.TextNode {
			out.WriteString(node.Data)
		}
		if c.brNewline && node.Type == html.ElementNode && (node.Data == "br" || node.Data == "p") {
			out.WriteByte('\n')
		}
		if node.FirstChild != nil {
			node = node.FirstChild
			continue
		}
		for node != scope && node.NextSibling == nil {
			node = node.Parent
			if c.brNewline && node.Type == html.ElementNode && node.Data == "p" {
				out.WriteByte('\n')
			}
		}
		if node == scope {
			break
		}
		node = node.NextSibling
	}
	if c.preserveWhitespace {
		return out.String(), nil
	}
	if c.pattern != nil {
		return strings.TrimSpace(out.String()), nil
	}
	return normalizeText(out.String(), c.brNewline), nil
}

func afterSubtree(node, scope *html.Node) *html.Node {
	for node != nil && node != scope {
		if node.NextSibling != nil {
			return node.NextSibling
		}
		node = node.Parent
	}
	return nil
}

func normalizeText(text string, newlines bool) string {
	if !newlines {
		return strings.Join(strings.Fields(text), " ")
	}
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = strings.Join(strings.Fields(lines[i]), " ")
	}
	return strings.Join(lines, "\n")
}
