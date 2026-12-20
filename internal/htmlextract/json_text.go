package htmlextract

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/haspadar/hobot/internal/jsonpointer"
)

// ValidateHTMLTextPaths bounds the paths independently of source data.
func ValidateHTMLTextPaths(paths []string) error {
	if len(paths) > 16 {
		return fmt.Errorf("html_text_paths exceeds 16 paths")
	}
	seen := map[string]bool{}
	for _, path := range paths {
		if !jsonpointer.Valid(path) || strings.Count(path, "/") > 32 || seen[path] {
			return fmt.Errorf("invalid or duplicate html_text_paths path")
		}
		seen[path] = true
	}
	return nil
}

type jsonTextBudget struct{ steps, count, source, nodes, work int }

// HTMLTextValues transforms only explicitly selected strings, without executing HTML.
func HTMLTextValues(ctx context.Context, value json.RawMessage, paths []string) (json.RawMessage, error) {
	if err := ValidateHTMLTextPaths(paths); err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return value, nil
	}
	if len(value) > MaxOutput {
		return nil, fmt.Errorf("JSON value exceeds output limit")
	}
	if _, err := jsonpointer.Parse(ctx, string(value)); err != nil {
		return nil, err
	}
	budget := &jsonTextBudget{}
	for _, path := range paths {
		var tokens []string
		if path != "" {
			for _, token := range strings.Split(path[1:], "/") {
				tokens = append(tokens, strings.NewReplacer("~1", "/", "~0", "~").Replace(token))
			}
		}
		var err error
		value, err = budget.walk(ctx, value, tokens)
		if err != nil {
			return nil, err
		}
		if len(value) > MaxOutput {
			return nil, fmt.Errorf("JSON value exceeds output limit")
		}
	}
	return value, nil
}

func (b *jsonTextBudget) walk(ctx context.Context, value json.RawMessage, tokens []string) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b.steps++
	if b.steps > 100000 {
		return nil, fmt.Errorf("html_text_paths exceeds traversal budget")
	}
	if string(value) == "null" {
		return value, nil
	}
	if len(tokens) == 0 {
		return b.text(ctx, value)
	}
	switch value[0] {
	case '{':
		if tokens[0] == "*" {
			return nil, fmt.Errorf("html_text_paths wildcard requires array")
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(value, &fields); err != nil {
			return nil, err
		}
		child, found := fields[tokens[0]]
		if !found {
			return value, nil
		}
		transformed, err := b.walk(ctx, child, tokens[1:])
		if err != nil {
			return nil, err
		}
		fields[tokens[0]] = transformed
		return json.Marshal(fields)
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(value, &items); err != nil {
			return nil, err
		}
		if tokens[0] == "*" {
			for i := range items {
				var err error
				items[i], err = b.walk(ctx, items[i], tokens[1:])
				if err != nil {
					return nil, err
				}
			}
		} else {
			index, err := strconv.Atoi(tokens[0])
			if err != nil || index < 0 || strconv.Itoa(index) != tokens[0] {
				return nil, fmt.Errorf("invalid html_text_paths array index")
			}
			if index >= len(items) {
				return value, nil
			}
			items[index], err = b.walk(ctx, items[index], tokens[1:])
			if err != nil {
				return nil, err
			}
		}
		return json.Marshal(items)
	default:
		return nil, fmt.Errorf("html_text_paths cannot traverse scalar")
	}
}

func (b *jsonTextBudget) text(ctx context.Context, value json.RawMessage) (json.RawMessage, error) {
	if value[0] != '"' {
		return nil, fmt.Errorf("html_text_paths target must be string or null")
	}
	var source string
	if err := json.Unmarshal(value, &source); err != nil {
		return nil, err
	}
	b.count++
	b.source += len(source)
	if b.count > 1024 || b.source > MaxSource {
		return nil, fmt.Errorf("html_text_paths exceeds string or source budget")
	}
	doc, err := Parse(ctx, source)
	if err != nil {
		return nil, err
	}
	b.nodes += len(doc.order)
	if b.nodes > maxNodes {
		return nil, fmt.Errorf("html_text_paths exceeds node budget")
	}
	result, err := doc.Read(ctx, Schema{Type: "spaced_text"})
	if err != nil {
		return nil, err
	}
	b.work += doc.work
	if b.work > maxWork {
		return nil, fmt.Errorf("html_text_paths exceeds work budget")
	}
	return result, nil
}
