package htmlextract

import (
	"fmt"
	"github.com/antchfx/xpath"
	"regexp"
	"slices"
	"strings"
)

// Keep compilation bounded and exclude extensions before invoking the engine.
// This is a lexical policy, not a second XPath parser; Compile validates grammar.
func compileXPath(source string) (expr *xpath.Expr, err error) {
	if source == "" {
		return nil, nil
	}
	if len(source) > 1024 {
		return nil, fmt.Errorf("xpath exceeds 1024 bytes")
	}
	if err := checkXPathSyntax(source); err != nil {
		return nil, err
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			expr = nil
			err = fmt.Errorf("invalid xpath: %v", recovered)
		}
	}()
	expr, err = xpath.Compile(source)
	if err != nil {
		return nil, fmt.Errorf("invalid xpath: %w", err)
	}
	return expr, nil
}

var xpathElementPath = regexp.MustCompile(`^/{0,2}(?:[A-Za-z_][A-Za-z0-9_.-]*::)?(?:[A-Za-z_][A-Za-z0-9_.-]*|\*|\.{1,2})(?:\[\])*(?:/{1,2}(?:[A-Za-z_][A-Za-z0-9_.-]*::)?(?:[A-Za-z_][A-Za-z0-9_.-]*|\*|\.{1,2})(?:\[\])*)*$`)

func checkXPathSyntax(source string) error {
	depth := 0
	var path strings.Builder
	reverseAxis, proximityFunction := false, false
	for i := 0; i < len(source); {
		ch := source[i]
		switch {
		case ch == '\'' || ch == '"':
			if depth == 0 {
				return fmt.Errorf("xpath must be an element path")
			}
			end := strings.IndexByte(source[i+1:], ch)
			if end < 0 {
				return fmt.Errorf("unclosed xpath string")
			}
			i += end + 2
		case ch == '[':
			if depth == 0 {
				path.WriteString("[]")
			}
			depth++
			i++
		case ch == ']':
			depth--
			i++
			if depth < 0 {
				return fmt.Errorf("invalid xpath predicate")
			}
		case xpathNameStart(ch):
			start := i
			for i < len(source) && (xpathNameStart(source[i]) || source[i] >= '0' && source[i] <= '9' || source[i] == '-' || source[i] == '.') {
				i++
			}
			name := source[start:i]
			if depth == 0 {
				path.WriteString(name)
			}
			rest := strings.TrimLeft(source[i:], " \t\r\n")
			if strings.HasPrefix(rest, "(") {
				if name == "position" || name == "last" {
					proximityFunction = true
				}
				if depth == 0 {
					return fmt.Errorf("xpath must be an element path")
				}
				if err := checkXPathFunction(name, rest); err != nil {
					return err
				}
			} else if strings.HasPrefix(rest, "::") {
				if strings.HasPrefix(name, "preceding") || strings.HasPrefix(name, "ancestor") {
					reverseAxis = true
				}
				if depth == 0 {
					path.WriteString("::")
				}
				if !slices.Contains([]string{"child", "descendant", "descendant-or-self", "self", "parent", "ancestor", "ancestor-or-self", "following-sibling", "preceding-sibling", "attribute"}, name) {
					return fmt.Errorf("unsupported xpath axis %q", name)
				}
				if depth == 0 && name == "attribute" {
					return fmt.Errorf("xpath must select elements")
				}
				i = len(source) - len(rest) + 2
			}
		case ch == ':' || ch == '$' || ch == '|' || ch == '&' || ch == '\\':
			return fmt.Errorf("xpath namespaces, variables, unions and extensions are unsupported")
		default:
			if depth == 0 {
				path.WriteByte(ch)
			}
			if depth == 0 && !strings.ContainsRune("/.* \t\r\n", rune(ch)) {
				return fmt.Errorf("xpath must be an element path")
			}
			i++
		}
	}
	if depth != 0 {
		return fmt.Errorf("unclosed xpath predicate")
	}
	if !xpathElementPath.MatchString(strings.TrimSpace(path.String())) {
		return fmt.Errorf("xpath must be an element path without unions or grouping")
	}
	if reverseAxis && proximityFunction {
		return fmt.Errorf("xpath position()/last() with reverse axes are unsupported; use numeric predicates")
	}
	return nil
}

func xpathNameStart(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch == '_'
}

// The upstream compiler accepts extra arguments for some functions. Enforce
// XPath arities here instead of silently ignoring malformed caller input.
func checkXPathFunction(name, call string) error {
	minimum, maximum := 0, 0
	switch name {
	case "normalize-space":
		maximum = 1
	case "contains", "starts-with":
		minimum, maximum = 2, 2
	case "concat":
		minimum, maximum = 2, 128
	case "not", "boolean", "count":
		minimum, maximum = 1, 1
	case "position", "last", "true", "false", "text", "node":
	default:
		return fmt.Errorf("unsupported xpath function or node test %q", name)
	}
	parens, brackets, commas := 1, 0, 0
	for i := 1; i < len(call); i++ {
		switch call[i] {
		case '\'', '"':
			end := strings.IndexByte(call[i+1:], call[i])
			if end < 0 {
				return fmt.Errorf("unclosed xpath string")
			}
			i += end + 1
		case '(':
			parens++
		case ')':
			parens--
			if parens == 0 {
				arguments := commas + 1
				if strings.TrimSpace(call[1:i]) == "" {
					arguments = 0
				}
				if arguments < minimum || arguments > maximum {
					return fmt.Errorf("invalid xpath argument count for %s", name)
				}
				return nil
			}
		case '[':
			brackets++
		case ']':
			brackets--
		case ',':
			if parens == 1 && brackets == 0 {
				commas++
			}
		}
	}
	return fmt.Errorf("unclosed xpath function %s", name)
}
