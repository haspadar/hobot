package htmlextract

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Document owns one parsed HTML tree; Read may be used for multiple schemas.
// Documents are scoped to one extraction operation and are not concurrent-safe.
type Document struct {
	root  *html.Node
	work  int
	order map[*html.Node]int
}

type contextReader struct {
	ctx context.Context
	io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

// Parse bounds tokens before building the HTML5 tree, then checks actual DOM depth.
// HTML5 error recovery is intentional; malformed HTML is not a schema error.
func Parse(ctx context.Context, source string) (*Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(source) > MaxSource {
		return nil, fmt.Errorf("HTML source exceeds %d bytes", MaxSource)
	}
	tokenizer := html.NewTokenizer(contextReader{ctx, strings.NewReader(source)})
	for count := 0; ; count++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if tokenizer.Next() == html.ErrorToken {
			if err := tokenizer.Err(); err != io.EOF {
				return nil, err
			}
			break
		}
		if count >= maxNodes {
			return nil, fmt.Errorf("HTML exceeds %d tokens", maxNodes)
		}
	}
	root, err := html.Parse(contextReader{ctx, strings.NewReader(source)})
	if err != nil {
		return nil, err
	}
	type entry struct {
		node  *html.Node
		depth int
	}
	stack := []entry{{root, 0}}
	count := 0
	order := make(map[*html.Node]int)
	for len(stack) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		count++
		order[e.node] = count
		if count > maxNodes || e.depth > maxDepth {
			return nil, fmt.Errorf("HTML exceeds %d nodes or depth %d", maxNodes, maxDepth)
		}
		for child := e.node.LastChild; child != nil; child = child.PrevSibling {
			stack = append(stack, entry{child, e.depth + 1})
		}
	}
	return &Document{root: root, order: order}, nil
}

func (d *Document) tick(ctx context.Context) error { return d.spend(ctx, 1) }

func (d *Document) spend(ctx context.Context, units int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.work += units
	if d.work > maxWork {
		return fmt.Errorf("HTML extraction exceeds %d work units", maxWork)
	}
	return nil
}

type budget struct{ bytes int }

func (b *budget) add(n int) error {
	b.bytes += n
	if b.bytes > MaxOutput {
		return fmt.Errorf("HTML value exceeds %d bytes", MaxOutput)
	}
	return nil
}

// Read returns one JSON value, with no partial output on errors.
// The work budget is shared by all Read calls on this document.
func (d *Document) Read(ctx context.Context, schema Schema) (json.RawMessage, error) {
	count := 0
	c, err := compile(schema, 1, &count)
	if err != nil {
		return nil, err
	}
	value, err := d.evaluate(ctx, d.root, c, "$", &budget{})
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if len(encoded) > MaxOutput {
		return nil, fmt.Errorf("HTML value exceeds %d bytes", MaxOutput)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return encoded, nil
}

func (d *Document) evaluate(ctx context.Context, scope *html.Node, c *compiled, path string, b *budget) (any, error) {
	selection := *c
	if c.searchAll {
		selection.all = true
	}
	nodes, err := d.selectNodes(ctx, scope, &selection)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(nodes) == 0 {
		if c.required {
			return nil, fmt.Errorf("%s: required element missing", path)
		}
		if c.all {
			return []any{}, b.add(2)
		}
		return nil, b.add(4)
	}
	if c.searchAll {
		return d.searchAssignment(ctx, nodes, c, b)
	}
	if !c.all {
		return d.value(ctx, scope, nodes[0], c, path, b)
	}
	values := make([]any, 0, len(nodes))
	if err := b.add(2 + len(nodes)); err != nil {
		return nil, err
	}
	for i, node := range nodes {
		value, err := d.value(ctx, scope, node, c, fmt.Sprintf("%s[%d]", path, i), b)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, nil
}

func (d *Document) value(ctx context.Context, scope, node *html.Node, c *compiled, path string, b *budget) (any, error) {
	if err := d.tick(ctx); err != nil {
		return nil, err
	}
	if c.kind == "object" {
		result := make(map[string]any, len(c.names))
		for _, name := range c.names {
			if err := b.add(len(name) + 4); err != nil {
				return nil, err
			}
			value, err := d.evaluate(ctx, node, c.fields[name], path+"."+name, b)
			if err != nil {
				return nil, err
			}
			result[name] = value
		}
		return result, nil
	}
	if c.kind == "spaced_text" {
		return d.spacedText(ctx, scope, node, c, b)
	}
	if c.kind == "json_script" {
		return d.jsonScript(ctx, node, c, b)
	}
	if c.kind == "json_assignment" {
		return d.jsonAssignment(ctx, node, c, b)
	}
	if c.kind == "inner_html" {
		return d.innerHTML(ctx, node, b)
	}
	var text string
	if c.attribute != "" {
		found := false
		for _, attr := range node.Attr {
			if attr.Key == c.attribute {
				text = attr.Val
				found = true
				break
			}
		}
		if !found {
			if c.required {
				return nil, fmt.Errorf("%s: required attribute %q missing", path, c.attribute)
			}
			return nil, b.add(4)
		}
	} else {
		var err error
		excluded, excludeErr := d.matchingSet(ctx, node, c.exclude)
		if excludeErr != nil {
			return nil, excludeErr
		}
		text, err = d.textExcluding(ctx, node, excluded)
		if err != nil {
			return nil, err
		}
	}
	if c.kind == "int" {
		integer, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: expected signed base-ten int64", path)
		}
		return integer, b.add(20)
	}
	return text, b.add(len(text) + 2)
}

func (d *Document) textExcluding(ctx context.Context, node *html.Node, excluded map[*html.Node]bool) (string, error) {
	var text strings.Builder
	stack := []*html.Node{node}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if err := d.tick(ctx); err != nil {
			return "", err
		}
		if excluded[n] || n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style" || n.Data == "template") {
			continue
		}
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
		for child := n.LastChild; child != nil; child = child.PrevSibling {
			stack = append(stack, child)
		}
	}
	return strings.Join(strings.Fields(text.String()), " "), nil
}
