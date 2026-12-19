package hobot

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStructuredCharsetLoopback(t *testing.T) {
	for _, declaration := range []string{"http", "meta"} {
		t.Run(declaration, func(t *testing.T) {
			body := []byte("<p>caf\xe9</p>")
			if declaration == "meta" {
				body = append([]byte(`<meta charset="ISO-8859-1">`), body...)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if declaration == "http" {
					w.Header().Set("Content-Type", "text/html; charset=ISO-8859-1")
				} else {
					w.Header().Set("Content-Type", "text/html")
				}
				_, _ = w.Write(body)
			}))
			defer server.Close()
			op := Operation{Requests: []Request{{Method: "GET", URL: server.URL}}, Results: namedSelections{"value": {Type: "html_value"}}}
			// Use the public request decoder to exercise validation as well as transport.
			response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, `{"mode":"plain","request":{"url":"`+server.URL+`"},"results":{"value":{"type":"html_value","schema":{"selector":"p"}}}}`)
			if !strings.Contains(response.Body.String(), "café") {
				t.Fatal(response.Body.String())
			}
			raw, err := (&PlainFetcher{}).Fetch(context.Background(), Operation{Requests: op.Requests, BodyEncoding: "base64"})
			if err != nil {
				t.Fatal(err)
			}
			if raw.Body != base64.StdEncoding.EncodeToString(body) {
				t.Fatal("base64 bytes changed")
			}
		})
	}
}

func TestStructuredXMLLoopback(t *testing.T) {
	for _, zipped := range []bool{false, true} {
		t.Run(map[bool]string{false: "xml", true: "gzip-file"}[zipped], func(t *testing.T) {
			source := `<urlset xmlns="urn:test">` + `<!--` + strings.Repeat("x", (4<<20)+1) + `-->` + `<url><loc>https://example.invalid/a</loc></url><url><loc>b&amp;c</loc></url></urlset>`
			body := []byte(source)
			if zipped {
				var b bytes.Buffer
				w := gzip.NewWriter(&b)
				if _, err := w.Write(body); err != nil {
					t.Fatal(err)
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				body = b.Bytes()
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				_, _ = w.Write(body)
			}))
			defer server.Close()
			response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, `{"mode":"plain","request":{"url":"`+server.URL+`"},"results":{"loc":{"type":"xml_value","xml_schema":{"path":["urlset","url","loc"],"namespace":"urn:test"}}}}`)
			if response.Code != 200 || !strings.Contains(response.Body.String(), `https://example.invalid/a`) || !strings.Contains(response.Body.String(), `b\u0026c`) {
				t.Fatal(response.Code, response.Body.String())
			}
		})
	}
}

func TestStructuredXMLBounds(t *testing.T) {
	for _, source := range []string{`<!DOCTYPE r><r/>`, `<r>&unknown;</r>`, `<r/><r/>`, `<r>`, strings.Repeat("<r>", 257) + strings.Repeat("</r>", 257), `<r>` + strings.Repeat("x", maxJSONSource) + `</r>`} {
		if _, err := readXML(context.Background(), []byte(source), xmlSchema{Path: []string{"r"}}); err == nil {
			t.Fatal("accepted invalid or excessive XML")
		}
	}
}

func TestStructuredXMLValues(t *testing.T) {
	for _, tc := range []struct{ source, want string }{{`<r><v>a<b>b</b>c</v><v/></r>`, `["abc",""]`}, {`<r/>`, `[]`}} {
		got, err := readXML(context.Background(), []byte(tc.source), xmlSchema{Path: []string{"r", "v"}})
		if err != nil || string(got) != tc.want {
			t.Fatalf("%s %v", got, err)
		}
	}
}

func TestStructuredXMLLargeArrayFilter(t *testing.T) {
	value := "https://example.invalid/skip/" + strings.Repeat("a", 115)
	source := `<r>` + strings.Repeat(`<v>`+value+`</v>`, 50000) + `<v>https://example.invalid/keep/a</v></r>`
	if len(source) < 7<<20 || len(source) > 8<<20 {
		t.Fatal(len(source))
	}
	if _, err := readXML(context.Background(), []byte(source), xmlSchema{Path: []string{"r", "v"}}); err == nil {
		t.Fatal("oversized array accepted")
	}
	got, err := readXML(context.Background(), []byte(source), xmlSchema{Path: []string{"r", "v"}, TextPrefix: "https://example.invalid/keep/"})
	if err != nil || string(got) != `["https://example.invalid/keep/a"]` {
		t.Fatalf("%s %v", got, err)
	}
}

func TestStructuredXMLGzipFailure(t *testing.T) {
	for _, source := range []string{`<r/>`, `<r>` + strings.Repeat("x", maxJSONSource) + `</r>`} {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		if _, err := w.Write([]byte(source)); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		body := b.Bytes()
		if len(source) < 100 {
			body[len(body)-8] ^= 0xff
		}
		if _, err := readXML(context.Background(), body, xmlSchema{Path: []string{"r"}}); err == nil {
			t.Fatal("invalid gzip accepted")
		}
	}
}
