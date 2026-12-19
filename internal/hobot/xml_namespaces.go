package hobot

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
)

// Validate namespace declarations before Token replaces lexical prefixes with URIs.
func validateXMLNamespaces(ctx context.Context, body []byte) error {
	d := xml.NewDecoder(bytes.NewReader(body))
	scopes := []map[string]string{}
	names := []xml.Name{}
	resolve := func(prefix string) (string, bool) {
		if prefix == "xml" {
			return "http://www.w3.org/XML/1998/namespace", true
		}
		for i := len(scopes) - 1; i >= 0; i-- {
			if uri, ok := scopes[i][prefix]; ok {
				return uri, uri != "" || prefix == ""
			}
		}
		return "", prefix == ""
	}
	for count := 0; ; count++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if count >= 1000000 {
			return fmt.Errorf("XML token limit exceeded")
		}
		tok, err := d.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(scopes) >= 256 {
				return fmt.Errorf("XML depth exceeds 256")
			}
			scope := map[string]string{}
			scopes = append(scopes, scope)
			lexical := map[xml.Name]bool{}
			for _, a := range t.Attr {
				if lexical[a.Name] {
					return fmt.Errorf("duplicate XML attribute")
				}
				lexical[a.Name] = true
				prefix := ""
				declaration := a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns"
				if !declaration {
					continue
				}
				if a.Name.Space == "xmlns" {
					prefix = a.Name.Local
				}
				if prefix == "xmlns" || a.Value == "http://www.w3.org/2000/xmlns/" || prefix == "xml" && a.Value != "http://www.w3.org/XML/1998/namespace" || prefix != "xml" && a.Value == "http://www.w3.org/XML/1998/namespace" || prefix != "" && a.Value == "" {
					return fmt.Errorf("invalid XML namespace declaration")
				}
				scope[prefix] = a.Value
			}
			if t.Name.Space == "xmlns" {
				return fmt.Errorf("invalid XML element prefix")
			}
			if _, ok := resolve(t.Name.Space); !ok {
				return fmt.Errorf("undeclared XML element prefix")
			}
			expanded := map[xml.Name]bool{}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
					continue
				}
				name := a.Name
				if name.Space != "" {
					uri, ok := resolve(name.Space)
					if !ok {
						return fmt.Errorf("undeclared XML attribute prefix")
					}
					name.Space = uri
				}
				if expanded[name] {
					return fmt.Errorf("duplicate expanded XML attribute")
				}
				expanded[name] = true
			}
			names = append(names, t.Name)
		case xml.EndElement:
			if len(names) == 0 || names[len(names)-1] != t.Name {
				return fmt.Errorf("mismatched XML end element")
			}
			names = names[:len(names)-1]
			scopes = scopes[:len(scopes)-1]
		}
	}
	if len(names) != 0 {
		return fmt.Errorf("unclosed XML element")
	}
	return nil
}
