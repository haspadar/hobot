package htmlextract

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/haspadar/hobot/internal/jsonpointer"
	"golang.org/x/net/html"
)

// A range follows document order, bounded by the current record, never the outer page.
func (d *Document) spacedText(ctx context.Context, scope, start *html.Node, c *compiled, b *budget) (string, error) {
	stops, err := d.matchingSet(ctx, scope, c.stopBefore)
	if err != nil {
		return "", err
	}
	excluded, err := d.matchingSet(ctx, scope, c.exclude)
	if err != nil {
		return "", err
	}
	limit := start
	if len(c.stopBefore) != 0 {
		limit = scope
	}
	var out strings.Builder
	for node := start; node != nil; {
		if err := d.tick(ctx); err != nil {
			return "", err
		}
		if node != start && stops[node] {
			break
		}
		skip := excluded[node] || node.Type == html.ElementNode && (node.Data == "script" || node.Data == "style" || node.Data == "template")
		text := " "
		if node.Type == html.TextNode && !skip {
			text = node.Data
		}
		if err := b.add(len(text)); err != nil {
			return "", err
		}
		out.WriteString(text)
		if !skip && node.FirstChild != nil {
			node = node.FirstChild
			continue
		}
		// Closing tags separate adjacent inline and block text as well as opening tags.
		for node != limit && node.NextSibling == nil {
			if err := d.tick(ctx); err != nil {
				return "", err
			}
			if err := b.add(1); err != nil {
				return "", err
			}
			out.WriteByte(' ')
			node = node.Parent
		}
		if node == limit {
			break
		}
		if err := b.add(1); err != nil {
			return "", err
		}
		out.WriteByte(' ')
		node = node.NextSibling
	}
	return strings.Join(strings.Fields(out.String()), " "), nil
}

func (d *Document) matchingSet(ctx context.Context, scope *html.Node, selectors []chain) (map[*html.Node]bool, error) {
	set := make(map[*html.Node]bool)
	if len(selectors) == 0 {
		return set, nil
	}
	nodes, err := d.selectNodes(ctx, scope, &compiled{selector: selectors, all: true})
	if err != nil {
		return nil, err
	}
	for _, node := range nodes {
		set[node] = true
	}
	return set, nil
}

func (d *Document) jsonAssignment(ctx context.Context, node *html.Node, c *compiled, b *budget) (any, error) {
	if node.Type != html.ElementNode || node.Data != "script" {
		return nil, fmt.Errorf("json_assignment requires a script element")
	}
	var source strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if err := d.spend(ctx, 1+len(child.Data)/64); err != nil {
			return nil, err
		}
		if child.Type == html.TextNode {
			source.WriteString(child.Data)
		}
	}
	text := source.String()
	offsets := assignmentOffsets(text, c.assignment)
	if len(offsets) == 0 {
		return nil, errAssignmentMissing
	}
	if len(offsets) != 1 {
		return nil, fmt.Errorf("expected exactly one standalone JSON assignment")
	}
	offset := offsets[0]
	if offset < 0 {
		return nil, fmt.Errorf("unsupported assignment syntax")
	}
	decoder := json.NewDecoder(strings.NewReader(text[offset:]))
	var value json.RawMessage
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("invalid JSON assignment: %w", err)
	}
	tail := strings.TrimSpace(text[offset+int(decoder.InputOffset()):])
	if tail != "" && !strings.HasPrefix(tail, ";") && !strings.HasPrefix(tail, "||") {
		return nil, fmt.Errorf("unsupported JSON assignment suffix")
	}
	if err := d.spend(ctx, 1+len(value)/64); err != nil {
		return nil, err
	}
	document, err := jsonpointer.Parse(ctx, string(value))
	if err != nil {
		return nil, err
	}
	value, err = document.Read(ctx, c.pointer, MaxOutput)
	if err != nil {
		return nil, err
	}
	if err := checkJSONType(value, c.valueType); err != nil {
		return nil, err
	}
	if c.itemsType != "" {
		var items []json.RawMessage
		if err := json.Unmarshal(value, &items); err != nil {
			return nil, err
		}
		for _, item := range items {
			if err := d.tick(ctx); err != nil {
				return nil, err
			}
			if err := checkJSONType(item, c.itemsType); err != nil {
				return nil, err
			}
		}
	}
	return value, b.add(len(value))
}

// Only standalone statements are candidates. Strings, templates and comments are
// skipped, not interpreted; arbitrary JavaScript grammar is intentionally unsupported.
func assignmentOffsets(source string, assignment *regexp.Regexp) []int {
	var offsets []int
	statement := true
	for i := 0; i < len(source); {
		ch := source[i]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			i++
			continue
		}
		if ch == '/' && i+1 < len(source) && source[i+1] == '/' {
			for i < len(source) && source[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < len(source) && source[i+1] == '*' {
			end := strings.Index(source[i+2:], "*/")
			if end < 0 {
				return []int{-1}
			}
			i += end + 4
			continue
		}
		// Regex literals and division need a full JavaScript grammar to distinguish.
		// Refuse them rather than recognizing fake assignments inside a regex.
		if ch == '/' {
			return []int{-1}
		}

		if i == 0 || !identifierByte(source[i-1]) {
			match := assignment.FindStringIndex(source[i:])
			if match != nil {
				if !statement {
					return []int{-1}
				}
				offsets = append(offsets, i+match[1])
			}
		}
		if ch == '"' || ch == '\'' || ch == '`' {
			quote := ch
			i++
			for i < len(source) {
				if quote == '`' && source[i] == '$' && i+1 < len(source) && source[i+1] == '{' {
					return []int{-1}
				}
				if source[i] == '\\' {
					i += 2
					continue
				}
				if source[i] == quote {
					i++
					break
				}
				i++
			}
			statement = false
			continue
		}
		statement = ch == ';'
		i++
	}
	return offsets
}

func identifierByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_' || b == '$' || b == '.'
}

func checkJSONType(value json.RawMessage, kind string) error {
	if kind == "" {
		return nil
	}
	first := strings.TrimSpace(string(value))[0]
	matches := kind == "array" && first == '[' || kind == "object" && first == '{' || kind == "string" && first == '"' || kind == "null" && first == 'n' || kind == "boolean" && (first == 't' || first == 'f') || kind == "number" && (first == '-' || first >= '0' && first <= '9')
	if !matches {
		return fmt.Errorf("expected JSON %s", kind)
	}
	return nil
}

var errAssignmentMissing = errors.New("JSON assignment missing")

// Search skips only missing assignments. Malformed or repeated state fails closed.
func (d *Document) searchAssignment(ctx context.Context, nodes []*html.Node, c *compiled, b *budget) (any, error) {
	var selected any
	found := false
	for _, node := range nodes {
		value, err := d.jsonAssignment(ctx, node, c, b)
		if errors.Is(err, errAssignmentMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if found {
			return nil, fmt.Errorf("ambiguous JSON assignment across script elements")
		}
		selected, found = value, true
	}
	if !found {
		return nil, errAssignmentMissing
	}
	return selected, nil
}
