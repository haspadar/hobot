package htmlextract

import (
	"context"

	"golang.org/x/net/html"
)

type matchKey struct {
	node *html.Node
	term int
}
type selectorMatcher struct {
	document *Document
	scope    *html.Node
	chain    chain
	memo     map[matchKey]bool
}

func (d *Document) selectNodes(ctx context.Context, scope *html.Node, c *compiled) ([]*html.Node, error) {
	if c.xpath != nil {
		return d.selectXPath(ctx, scope, c)
	}
	if len(c.selector) == 0 {
		return []*html.Node{scope}, d.tick(ctx)
	}
	matchers := make([]selectorMatcher, len(c.selector))
	for i, chain := range c.selector {
		matchers[i] = selectorMatcher{d, scope, chain, make(map[matchKey]bool)}
	}
	var result []*html.Node
	stack := []*html.Node{}
	for child := scope.LastChild; child != nil; child = child.PrevSibling {
		stack = append(stack, child)
	}
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if err := d.tick(ctx); err != nil {
			return nil, err
		}
		if node.Type == html.ElementNode {
			for i := range matchers {
				match, err := matchers[i].matches(ctx, node, len(matchers[i].chain)-1)
				if err != nil {
					return nil, err
				}
				if match {
					result = append(result, node)
					break
				}
			}
			if len(result) > 0 && !c.all {
				return result, nil
			}
		}
		for child := node.LastChild; child != nil; child = child.PrevSibling {
			stack = append(stack, child)
		}
	}
	return result, nil
}

func (m *selectorMatcher) matches(ctx context.Context, node *html.Node, index int) (bool, error) {
	if err := m.document.tick(ctx); err != nil {
		return false, err
	}
	if node == nil || node == m.scope || node.Type != html.ElementNode {
		return false, nil
	}
	key := matchKey{node, index}
	if value, ok := m.memo[key]; ok {
		return value, nil
	}
	term := m.chain[index]
	matched := false
	if term.match.Match(node) {
		if index == 0 {
			matched = true
		} else {
			relation := term.relation
			candidate := node.Parent
			if relation == '+' || relation == '~' {
				candidate = previousElement(node)
			}
			for candidate != nil && candidate != m.scope {
				value, err := m.matches(ctx, candidate, index-1)
				if err != nil {
					return false, err
				}
				if value {
					matched = true
					break
				}
				if relation == '>' || relation == '+' {
					break
				}
				if relation == '~' {
					candidate = previousElement(candidate)
				} else {
					candidate = candidate.Parent
				}
			}
		}
	}
	m.memo[key] = matched
	return matched, nil
}

func previousElement(node *html.Node) *html.Node {
	for n := node.PrevSibling; n != nil; n = n.PrevSibling {
		if n.Type == html.ElementNode {
			return n
		}
	}
	return nil
}
