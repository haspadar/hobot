// Package htmlextract evaluates bounded declarative schemas without I/O or scripts.
package htmlextract

import (
	"fmt"
	"maps"
	"slices"

	"github.com/andybalholm/cascadia"
	"github.com/antchfx/xpath"
)

const (
	MaxSource = 4 << 20
	MaxOutput = 4 << 20
	maxNodes  = 50000
	maxDepth  = 256
	maxWork   = 2000000
)

// Schema selects elements inside its parent with CSS or XPath; empty paths use the parent.
// All returns an array. Missing optional singles become null, while required values fail.
type Schema struct {
	XPath     string            `json:"xpath,omitempty"`
	Selector  string            `json:"selector,omitempty"`
	All       bool              `json:"all,omitempty"`
	Type      string            `json:"type,omitempty"`
	Attribute string            `json:"attribute,omitempty"`
	Fields    map[string]Schema `json:"fields,omitempty"`
	Required  bool              `json:"required,omitempty"`
}

type compiled struct {
	xpath           *xpath.Expr
	selector        []chain
	all, required   bool
	kind, attribute string
	fields          map[string]*compiled
	names           []string
}

// Validate checks a schema without parsing HTML.
func Validate(schema Schema) error {
	count := 0
	_, err := compile(schema, 1, &count)
	return err
}

func compile(s Schema, depth int, count *int) (*compiled, error) {
	*count++
	if depth > 8 || *count > 128 {
		return nil, fmt.Errorf("schema exceeds depth 8 or 128 nodes")
	}
	if s.Selector != "" && s.XPath != "" {
		return nil, fmt.Errorf("selector and xpath are mutually exclusive")
	}
	expression, err := compileXPath(s.XPath)
	if err != nil {
		return nil, err
	}
	selectors, err := compileSelector(s.Selector)
	if err != nil {
		return nil, err
	}
	kind := s.Type
	if kind == "" {
		kind = "text"
	}
	c := &compiled{xpath: expression, selector: selectors, all: s.All, required: s.Required, kind: kind, attribute: s.Attribute}
	switch kind {
	case "object":
		if len(s.Fields) == 0 || s.Attribute != "" {
			return nil, fmt.Errorf("object requires fields without attribute")
		}
		c.names = slices.Sorted(maps.Keys(s.Fields))
		c.fields = make(map[string]*compiled, len(c.names))
		for _, name := range c.names {
			if len(name) == 0 || len(name) > 64 {
				return nil, fmt.Errorf("field name must be 1..64 bytes")
			}
			field, err := compile(s.Fields[name], depth+1, count)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", name, err)
			}
			c.fields[name] = field
		}
	case "text", "int", "attr", "inner_html":
		if len(s.Fields) != 0 {
			return nil, fmt.Errorf("fields require object")
		}
		if kind == "attr" && s.Attribute == "" {
			return nil, fmt.Errorf("attr requires attribute")
		}
		if (kind == "text" || kind == "inner_html") && s.Attribute != "" {
			return nil, fmt.Errorf("%s does not accept attribute", kind)
		}
		if len(s.Attribute) > 128 {
			return nil, fmt.Errorf("attribute exceeds 128 bytes")
		}
	default:
		return nil, fmt.Errorf("unknown extraction type %q", kind)
	}
	return c, nil
}

type term struct {
	match cascadia.Selector
	// Relationship to the preceding term: descendant, child, adjacent or sibling.
	relation byte
}
type chain []term

// Split only outside attribute strings. Pseudo-classes and escapes are deliberately
// excluded: every matcher handles one compound and traversal is budgeted here.
func compileSelector(selector string) ([]chain, error) {
	if selector == "" {
		return nil, nil
	}
	if len(selector) > 256 {
		return nil, fmt.Errorf("selector exceeds 256 bytes")
	}
	var groups []chain
	var terms chain
	start, bracket := -1, 0
	var quote byte
	var relation byte = ' '
	flush := func(end int) error {
		if start < 0 {
			return nil
		}
		match, err := cascadia.Compile(selector[start:end])
		if err != nil {
			return fmt.Errorf("invalid CSS selector: %w", err)
		}
		terms = append(terms, term{match: match, relation: relation})
		if len(terms) > 16 {
			return fmt.Errorf("selector exceeds 16 compounds")
		}
		relation = ' '
		start = -1
		return nil
	}
	for i := 0; i < len(selector); i++ {
		ch := selector[i]
		if ch == '\\' {
			return nil, fmt.Errorf("CSS escapes are not supported")
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if bracket > 0 {
			if ch == '\'' || ch == '"' {
				quote = ch
			}
			if ch == ']' {
				bracket--
			}
			continue
		}
		switch ch {
		case '[':
			bracket++
			if start < 0 {
				start = i
			}
		case ':':
			return nil, fmt.Errorf("CSS pseudo-classes and pseudo-elements are not supported")
		case ' ', '\t', '\n', '\r', '\f':
			if err := flush(i); err != nil {
				return nil, err
			}
		case '>', '+', '~', ',':
			if err := flush(i); err != nil {
				return nil, err
			}
			if len(terms) == 0 || relation != ' ' {
				return nil, fmt.Errorf("invalid CSS combinator")
			}
			if ch == ',' {
				groups = append(groups, terms)
				terms = nil
				if len(groups) >= 8 {
					return nil, fmt.Errorf("selector exceeds 8 groups")
				}
			} else {
				relation = ch
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if quote != 0 || bracket != 0 {
		return nil, fmt.Errorf("unclosed CSS attribute selector")
	}
	if err := flush(len(selector)); err != nil {
		return nil, err
	}
	if len(terms) == 0 || relation != ' ' {
		return nil, fmt.Errorf("incomplete CSS selector")
	}
	return append(groups, terms), nil
}
