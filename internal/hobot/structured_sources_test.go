package hobot

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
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

func TestStructuredTextMatches(t *testing.T) {
	source := `<img src="a_orig.jpg"><script>"b_orig.jpg"</script><!-- c_orig.jpg -->`
	got, err := readTextMatches(context.Background(), []byte(source), "text/html", `[A-Za-z0-9._/-]+_orig\.jpg`)
	if err != nil || string(got) != `["a_orig.jpg","b_orig.jpg","c_orig.jpg"]` {
		t.Fatalf("%s %v", got, err)
	}
}

func TestStructuredTextMatchBounds(t *testing.T) {
	for _, tc := range []struct{ source, pattern string }{{"a", "["}, {"a", strings.Repeat("a", 1025)}, {strings.Repeat("a", 10001), "a"}, {strings.Repeat("a", maxOutput+1), "a+"}} {
		if _, err := readTextMatches(context.Background(), []byte(tc.source), "text/plain; charset=utf-8", tc.pattern); err == nil {
			t.Fatal("invalid or excessive matches accepted")
		}
	}
}

func TestStructuredTextRawSourceLimit(t *testing.T) {
	if _, err := readTextMatches(context.Background(), make([]byte, maxJSONSource+1), "text/plain; charset=utf-8", "a"); err == nil || !strings.Contains(err.Error(), "text source exceeds") {
		t.Fatalf("oversized raw text source: %v", err)
	}
}

func TestStructuredXMLTrim(t *testing.T) {
	for _, trim := range []bool{false, true} {
		got, err := readXML(context.Background(), []byte("<r><v>\n  https://example.invalid/catalog/a \t\n</v></r>"), xmlSchema{Path: []string{"r", "v"}, TextPrefix: "https://example.invalid/", TrimSpace: trim})
		want := `[]`
		if trim {
			want = `["https://example.invalid/catalog/a"]`
		}
		if err != nil || string(got) != want {
			t.Fatalf("%s %v", got, err)
		}
	}
}

func TestStructuredMatchesLoopback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<script>"a_orig.jpg"</script><!-- b_orig.jpg -->`))
	}))
	defer server.Close()
	response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, `{"mode":"plain","request":{"url":"`+server.URL+`"},"results":{"images":{"type":"regex_matches","pattern":"[A-Za-z0-9._/-]+_orig\\.jpg"}}}`)
	if response.Code != 200 || !strings.Contains(response.Body.String(), `["a_orig.jpg","b_orig.jpg"]`) {
		t.Fatal(response.Code, response.Body.String())
	}
}

func TestStructuredXMLGzipLayersAndBOM(t *testing.T) {
	for _, layers := range []int{0, 1, 2} {
		t.Run(string(rune('0'+layers)), func(t *testing.T) {
			body := append([]byte{0xef, 0xbb, 0xbf}, []byte(`<r><v>a</v></r>`)...)
			for i := 0; i < layers; i++ {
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
				if layers > 0 {
					w.Header().Set("Content-Encoding", "gzip")
				}
				_, _ = w.Write(body)
			}))
			defer server.Close()
			response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, `{"mode":"plain","request":{"url":"`+server.URL+`"},"results":{"values":{"type":"xml_value","xml_schema":{"path":["r","v"]}}}}`)
			if response.Code != 200 || !strings.Contains(response.Body.String(), `["a"]`) {
				t.Fatal(response.Code, response.Body.String())
			}
		})
	}
}

func TestStructuredXMLAmbiguousNamespaces(t *testing.T) {
	for _, source := range []string{`<r a="1" a="2"/>`, `<p:r/>`, `<r p:a="1"/>`, `<r xmlns:a="urn:a" xmlns:b="urn:a" a:x="1" b:x="2"/>`, " <r/>\xef\xbb\xbf"} {
		if _, err := readXML(context.Background(), []byte(source), xmlSchema{Path: []string{"r"}}); err == nil {
			t.Fatalf("accepted %q", source)
		}
	}
}

func TestStructuredTextWorkLimit(t *testing.T) {
	if _, err := readTextMatches(context.Background(), []byte(strings.Repeat("a", 65536)), "text/plain; charset=utf-8", `[ab]{1000}c`); err == nil || !strings.Contains(err.Error(), "work") {
		t.Fatal(err)
	}
}

func TestStructuredTextRepeatedWork(t *testing.T) {
	for _, n := range []int{4096, 8192} {
		got, err := readTextMatches(context.Background(), []byte(strings.Repeat("a", n)), "text/plain; charset=utf-8", `a*z|a`)
		if got != nil || err == nil || !strings.Contains(err.Error(), "work") {
			t.Fatalf("%d: %s %v", n, got, err)
		}
	}
}

func TestStructuredTextPatternSubset(t *testing.T) {
	for _, pattern := range []string{`a*`, `a?|b`, `(?:)`, `^a`, `a$`, `\ba`, `a\B`, `(?m)^a`, `a*z|`} {
		if _, _, err := compileTextPattern(pattern); err == nil {
			t.Fatalf("accepted %q", pattern)
		}
	}
}

func TestStructuredTextReaderParity(t *testing.T) {
	for _, pattern := range []string{`a+`, `a*z|a`, `(?i)(ab|é)+`, `a(?:b?)`, `https://example\.invalid/[^"\x27\s)]+_orig\.jpg`} {
		for _, source := range []string{"", "aaab aa", "éABé ab", `<script>https://example.invalid/a_orig.jpg</script><!-- https://example.invalid/b_orig.jpg -->`, "a世ab"} {
			re := regexp.MustCompile(pattern)
			want := []string{}
			for _, index := range re.FindAllIndex([]byte(source), -1) {
				want = append(want, source[index[0]:index[1]])
			}
			encoded, err := json.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			got, err := readTextMatches(context.Background(), []byte(source), "text/plain; charset=utf-8", pattern)
			if err != nil || string(got) != string(encoded) {
				t.Fatalf("%q %q: %s want %s: %v", pattern, source, got, encoded, err)
			}
		}
	}
}

// Cancel deterministically during regexp reads, independent of scheduler timing.
type textScanContext struct {
	context.Context
	calls   int
	failure error
}

func (c *textScanContext) Err() error {
	c.calls++
	if c.calls >= 100 {
		return c.failure
	}
	return nil
}
func TestStructuredTextSearchCancellation(t *testing.T) {
	for _, failure := range []error{context.Canceled, context.DeadlineExceeded} {
		ctx := &textScanContext{Context: context.Background(), failure: failure}
		got, err := readTextMatches(ctx, []byte(strings.Repeat("a", 8192)), "text/plain; charset=utf-8", `a*z|a`)
		if got != nil || !errors.Is(err, failure) {
			t.Fatalf("%s %v", got, err)
		}
	}
}
