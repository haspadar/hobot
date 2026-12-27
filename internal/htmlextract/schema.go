// Package htmlextract evaluates bounded declarative schemas without I/O or scripts.
package htmlextract

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/haspadar/hobot/internal/jsonpointer"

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
// All returns an array except for count/exists, which reject All and return scalars.
// Missing optional conversions become null; count/exists return zero/false.
type Schema struct {
	HTMLTextPaths      []string          `json:"html_text_paths,omitempty"`
	Declaration        string            `json:"declaration,omitempty"`
	Wrapper            string            `json:"wrapper,omitempty"`
	PreserveWhitespace bool              `json:"preserve_whitespace,omitempty"`
	Split              string            `json:"split,omitempty"`
	RemovePattern      string            `json:"remove_pattern,omitempty"`
	MatchAll           bool              `json:"match_all,omitempty"`
	Pattern            string            `json:"pattern,omitempty"`
	Group              int               `json:"group,omitempty"`
	BRNewline          bool              `json:"br_newline,omitempty"`
	SearchAll          bool              `json:"search_all,omitempty"`
	XPath              string            `json:"xpath,omitempty"`
	Selector           string            `json:"selector,omitempty"`
	All                bool              `json:"all,omitempty"`
	Type               string            `json:"type,omitempty"`
	Attribute          string            `json:"attribute,omitempty"`
	Param              string            `json:"param,omitempty"`
	Fields             map[string]Schema `json:"fields,omitempty"`
	Pointer            string            `json:"pointer,omitempty"`
	ValueType          string            `json:"value_type,omitempty"`
	ItemsType          string            `json:"items_type,omitempty"`
	Assignment         string            `json:"assignment,omitempty"`
	ExcludeXPath       string            `json:"exclude_xpath,omitempty"`
	Exclude            string            `json:"exclude,omitempty"`
	StopBefore         string            `json:"stop_before,omitempty"`
	Required           bool              `json:"required,omitempty"`
}

type compiled struct {
	htmlTextPaths                 []string
	declaration                   bool
	wrapper                       string
	preserveWhitespace            bool
	split                         string
	remove                        *compiled
	matchAll                      bool
	pattern                       *regexp.Regexp
	group, patternCost            int
	brNewline                     bool
	searchAll                     bool
	pointer, valueType, itemsType string
	xpath                         *xpath.Expr
	selector                      []chain
	all, required                 bool
	kind, attribute, param        string
	fields                        map[string]*compiled
	names                         []string
	assignment                    *regexp.Regexp
	excludeXPath                  *xpath.Expr
	exclude, stopBefore           []chain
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
	if s.Param != "" && kind != "query_param" {
		return nil, fmt.Errorf("param requires query_param")
	}
	if kind == "query_param" {
		if len(s.Param) == 0 || len(s.Param) > 128 {
			return nil, fmt.Errorf("query_param requires param of 1..128 bytes")
		}
		c.param = s.Param
	}
	if err := c.compileTextOptions(s); err != nil {
		return nil, err
	}
	if err := c.compileReadyOptions(s); err != nil {
		return nil, err
	}
	switch kind {
	case "count", "exists":
		if s.All || s.Attribute != "" || len(s.Fields) != 0 {
			return nil, fmt.Errorf("%s does not accept all, attribute or fields", kind)
		}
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
	case "text", "int", "attr", "inner_html", "spaced_text", "json_assignment", "json_script", "query_param":
		if len(s.Fields) != 0 {
			return nil, fmt.Errorf("fields require object")
		}
		if (kind == "attr" || kind == "query_param") && s.Attribute == "" {
			return nil, fmt.Errorf("%s requires attribute", kind)
		}
		if (kind == "text" || kind == "inner_html" || kind == "spaced_text" || kind == "json_assignment" || kind == "json_script") && s.Attribute != "" {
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

// Assignment syntax is deliberately limited to names, never executable expressions.
var assignmentName = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*(\.[A-Za-z_$][A-Za-z0-9_$]*)*$`)

func (c *compiled) compileReadyOptions(s Schema) error {
	if s.HTMLTextPaths != nil {
		if c.kind != "json_script" {
			return fmt.Errorf("html_text_paths requires json_script")
		}
		if err := ValidateHTMLTextPaths(s.HTMLTextPaths); err != nil {
			return err
		}
		c.htmlTextPaths = s.HTMLTextPaths
	}
	if s.Wrapper != "" && (c.kind != "json_assignment" || s.Wrapper != "json_parse_stringify") {
		return fmt.Errorf("wrapper requires json_assignment and value json_parse_stringify")
	}
	c.wrapper = s.Wrapper
	if s.Declaration != "" && (s.Declaration != "let" || c.kind != "json_assignment" || !regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`).MatchString(s.Assignment)) {
		return fmt.Errorf("declaration let requires json_assignment and a simple identifier")
	}
	c.declaration = s.Declaration != ""
	if (s.SearchAll || s.Assignment != "") && c.kind != "json_assignment" {
		return fmt.Errorf("assignment and search_all require json_assignment")
	}
	if (s.Pointer != "" || s.ValueType != "" || s.ItemsType != "") && c.kind != "json_assignment" && c.kind != "json_script" {
		return fmt.Errorf("assignment requires json_assignment")
	}
	if s.Exclude != "" && s.ExcludeXPath != "" {
		return fmt.Errorf("exclude and exclude_xpath are mutually exclusive")
	}
	if (s.Exclude != "" || s.ExcludeXPath != "") && c.kind != "text" && c.kind != "spaced_text" {
		return fmt.Errorf("exclude and exclude_xpath require text or spaced_text")
	}
	if s.StopBefore != "" && c.kind != "spaced_text" && c.kind != "text" {
		return fmt.Errorf("exclude and stop_before require spaced_text")
	}
	if c.kind == "json_assignment" || c.kind == "json_script" {
		if s.SearchAll && s.All {
			return fmt.Errorf("search_all cannot combine with all")
		}
		c.searchAll = s.SearchAll
		if !jsonpointer.Valid(s.Pointer) {
			return fmt.Errorf("invalid assignment JSON pointer")
		}
		if !validJSONType(s.ValueType) || !validJSONType(s.ItemsType) {
			return fmt.Errorf("invalid JSON type constraint")
		}
		if s.ItemsType != "" && s.ValueType != "array" {
			return fmt.Errorf("items_type requires value_type array")
		}
		c.pointer, c.valueType, c.itemsType = s.Pointer, s.ValueType, s.ItemsType
		if c.kind == "json_script" {
			return nil
		}
		if len(s.Assignment) > 128 || !assignmentName.MatchString(s.Assignment) {
			return fmt.Errorf("json_assignment requires a dotted identifier of 1..128 bytes")
		}
		c.assignment = regexp.MustCompile(`^` + regexp.QuoteMeta(s.Assignment) + `\s*=\s*`)
	}
	var err error
	c.excludeXPath, err = compileXPath(s.ExcludeXPath)
	if err != nil {
		return fmt.Errorf("exclude_xpath: %w", err)
	}
	c.exclude, err = compileSelector(s.Exclude)
	if err != nil {
		return fmt.Errorf("exclude: %w", err)
	}
	c.stopBefore, err = compileSelector(s.StopBefore)
	if err != nil {
		return fmt.Errorf("stop_before: %w", err)
	}
	return nil
}

func validJSONType(value string) bool {
	return value == "" || value == "array" || value == "object" || value == "string" || value == "number" || value == "boolean" || value == "null"
}
