package hobot

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

type xmlSchema struct {
	TrimSpace  bool     `json:"trim_space,omitempty"`
	TextPrefix string   `json:"text_prefix,omitempty"`
	Path       []string `json:"path"`
	Namespace  string   `json:"namespace,omitempty"`
}

func (s xmlSchema) validate() error {
	if len(s.Path) == 0 || len(s.Path) > 32 || len(s.Namespace) > 1024 || len(s.TextPrefix) > 1024 {
		return fmt.Errorf("XML path requires 1..32 elements and namespace at most 1024 bytes")
	}
	for _, name := range s.Path {
		if len(name) == 0 || len(name) > 128 || !utf8.ValidString(name) || strings.ContainsAny(name, ":/ \t\r\n") {
			return fmt.Errorf("invalid XML local element name")
		}
	}
	return nil
}

func hasResultType(selections namedSelections, kind string) bool {
	for _, s := range selections {
		if s.Type == kind {
			return true
		}
	}
	return false
}

func xmlSource(body []byte) ([]byte, error) {
	if len(body) >= 2 && body[0] == 0x1f && body[1] == 0x8b {
		r, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		defer func() { _ = r.Close() }()
		body, err = io.ReadAll(io.LimitReader(r, maxJSONSource+1))
		if err != nil {
			return nil, err
		}
	}
	if len(body) > maxJSONSource {
		return nil, fmt.Errorf("XML source exceeds %d bytes", maxJSONSource)
	}
	return body, nil
}

func readXML(ctx context.Context, body []byte, schema xmlSchema) (json.RawMessage, error) {
	body, err := xmlSource(body)
	if err != nil {
		return nil, err
	}
	body = bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf})
	if err := validateXMLNamespaces(ctx, body); err != nil {
		return nil, err
	}
	d := xml.NewDecoder(bytes.NewReader(body))
	stack := make([]xml.Name, 0, 32)
	values := []string{}
	var text strings.Builder
	selected := false
	roots, size := 0, 2
	for tokens := 0; ; tokens++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if tokens >= 1000000 {
			return nil, fmt.Errorf("XML token limit exceeded")
		}
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := token.(type) {
		case xml.Directive:
			return nil, fmt.Errorf("XML directives are forbidden")
		case xml.StartElement:
			if len(stack) == 0 {
				roots++
				if roots > 1 {
					return nil, fmt.Errorf("XML requires one root")
				}
			}
			stack = append(stack, t.Name)
			if len(stack) > 256 {
				return nil, fmt.Errorf("XML depth exceeds 256")
			}
			if len(stack) == len(schema.Path) {
				selected = true
				for i, n := range stack {
					if n.Local != schema.Path[i] || n.Space != schema.Namespace {
						selected = false
						break
					}
				}
			}
		case xml.CharData:
			if len(stack) == 0 && strings.TrimSpace(string(t)) != "" {
				return nil, fmt.Errorf("text outside XML root")
			}
			if selected {
				if text.Len()+len(t) > maxOutput {
					return nil, fmt.Errorf("XML text exceeds output limit")
				}
				text.Write(t)
			}
		case xml.EndElement:
			if selected && len(stack) == len(schema.Path) {
				value := text.String()
				if schema.TrimSpace {
					value = strings.TrimSpace(value)
				}
				encoded, err := json.Marshal(value)
				if err != nil {
					return nil, err
				}
				if !strings.HasPrefix(value, schema.TextPrefix) {
					text.Reset()
					selected = false
					stack = stack[:len(stack)-1]
					continue
				}
				size += len(encoded) + 1
				if size > maxOutput {
					return nil, fmt.Errorf("XML results exceed output limit")
				}
				values = append(values, value)
				text.Reset()
				selected = false
			}
			stack = stack[:len(stack)-1]
		}
	}
	if roots != 1 {
		return nil, fmt.Errorf("XML requires one root")
	}
	return json.Marshal(values)
}
