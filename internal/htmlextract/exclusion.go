package htmlextract

import (
	"context"
	"fmt"

	"golang.org/x/net/html"
)

// CSS retains record-wide range semantics; XPath always uses the selected element
// as its isolated root. Neither path mutates the shared parsed document.
func (d *Document) exclusionSet(ctx context.Context, scope, selected *html.Node, c *compiled) (map[*html.Node]bool, error) {
	if c.excludeXPath == nil {
		return d.matchingSet(ctx, scope, c.exclude)
	}
	nodes, err := d.selectXPath(ctx, selected, &compiled{xpath: c.excludeXPath, all: true})
	if err != nil {
		return nil, fmt.Errorf("exclude_xpath: %w", err)
	}
	set := make(map[*html.Node]bool, len(nodes))
	for _, node := range nodes {
		if err := d.tick(ctx); err != nil {
			return nil, err
		}
		if node != selected {
			set[node] = true
		}
	}
	return set, nil
}
