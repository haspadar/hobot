package htmlextract

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestReadInnerHTML(t *testing.T) {
	const source = `<main><section><p> First <a href="/a?x=1&amp;y=2">link</a><br>next &amp; last </p><p></p></section><aside>outside</aside></main>`
	for _, tt := range []struct {
		name   string
		schema Schema
		want   string
	}{
		{"children", Schema{Selector: "section", Type: "inner_html"}, `"<p> First <a href=\"/a?x=1&amp;y=2\">link</a><br/>next &amp; last </p><p></p>"`},
		{"xpath", Schema{XPath: "//section/p[1]", Type: "inner_html"}, `" First <a href=\"/a?x=1&amp;y=2\">link</a><br/>next &amp; last "`},
		{"all", Schema{Selector: "p", All: true, Type: "inner_html"}, `[" First <a href=\"/a?x=1&amp;y=2\">link</a><br/>next &amp; last ",""]`},
		{"missing", Schema{Selector: "nav", Type: "inner_html"}, `null`},
		{"missing all", Schema{Selector: "nav", All: true, Type: "inner_html"}, `[]`},
		{"empty", Schema{Selector: "br", Type: "inner_html", Required: true}, `""`},
		{"nested current and isolation", Schema{Selector: "section", Type: "object", Fields: map[string]Schema{
			"markup": {Type: "inner_html"}, "outside": {XPath: "//aside", Type: "inner_html"},
		}}, `{"markup":"<p> First <a href=\"/a?x=1&amp;y=2\">link</a><br/>next &amp; last </p><p></p>","outside":null}`},
		{"literal markup", Schema{Selector: "div", Type: "inner_html"}, `null`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), tt.schema)
			if err != nil || !sameJSON(got, tt.want) {
				t.Fatalf("got=%s err=%v want=%s", got, err, tt.want)
			}
		})
	}
}

func TestInnerHTMLRejectsIncompatibleOptions(t *testing.T) {
	for _, schema := range []Schema{
		{Type: "inner_html", Attribute: "href"},
		{Type: "inner_html", Fields: map[string]Schema{"x": {}}},
	} {
		if err := Validate(schema); err == nil {
			t.Fatalf("accepted %+v", schema)
		}
	}
}

func TestInnerHTMLRequiredMissing(t *testing.T) {
	doc, err := Parse(t.Context(), "<p></p>")
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Read(t.Context(), Schema{Selector: "aside", Type: "inner_html", Required: true})
	if got != nil || err == nil || !strings.Contains(err.Error(), "required element missing") {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestInnerHTMLBudgets(t *testing.T) {
	for _, tt := range []struct {
		name, source, message string
		work                  int
	}{
		{"rendered expansion", "<p>" + strings.Repeat("&", MaxOutput/4) + "</p>", "bytes", 0},
		{"json expansion", "<p>" + strings.Repeat("<b></b>", 6000) + "</p>", "bytes", 0},
		{"shared work", "<p><a>link</a><br>next</p>", "work units", maxWork - 10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(t.Context(), tt.source)
			if err != nil {
				t.Fatal(err)
			}
			doc.work = tt.work
			schema := Schema{Selector: "p", Type: "inner_html"}
			if tt.name == "json expansion" {
				schema = Schema{Type: "object", Fields: map[string]Schema{}}
				for i := range 32 {
					schema.Fields[string(rune('A'+i))] = Schema{Selector: "p", Type: "inner_html"}
				}
			}
			got, err := doc.Read(t.Context(), schema)
			if got != nil || err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Fatalf("got bytes=%d err=%v", len(got), err)
			}
		})
	}
}

func TestInnerHTMLCancellation(t *testing.T) {
	doc, err := Parse(t.Context(), "<p>link</p>")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := doc.Read(ctx, Schema{Selector: "p", Type: "inner_html"})
	if got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestInnerHTMLRawTextParent(t *testing.T) {
	const literal = `if (a < b && c > d) {}`
	for _, tag := range []string{"script", "style", "xmp", "iframe", "noembed", "noframes", "noscript", "plaintext"} {
		t.Run(tag, func(t *testing.T) {
			source := "<" + tag + ">" + literal
			if tag != "plaintext" {
				source += "</" + tag + ">"
			}
			doc, err := Parse(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), Schema{Selector: tag, Type: "inner_html"})
			if err != nil || !sameJSON(got, `"`+literal+`"`) {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
}

func TestInnerHTMLForeignTextEscaping(t *testing.T) {
	doc, err := Parse(t.Context(), `<svg><script>a &lt; b &amp; c</script></svg>`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Read(t.Context(), Schema{Selector: "script", Type: "inner_html"})
	if err != nil || !sameJSON(got, `"a &lt; b &amp; c"`) {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestInnerHTMLRejectsDocumentScope(t *testing.T) {
	for _, schema := range []Schema{
		{Type: "inner_html"},
		{Type: "object", Fields: map[string]Schema{"value": {Type: "inner_html"}}},
	} {
		doc, err := Parse(t.Context(), `<p>inside</p><aside>outside</aside>`)
		if err != nil {
			t.Fatal(err)
		}
		got, err := doc.Read(t.Context(), schema)
		if got != nil || err == nil || !strings.Contains(err.Error(), "selected element") {
			t.Fatalf("got=%s err=%v", got, err)
		}
	}
}

func TestInnerHTMLForeignAncestorRendering(t *testing.T) {
	for _, tt := range []struct{ source, want string }{
		{`<math><mtext><table><mglyph><style><img src=x onerror=alert(1)>`, `"&lt;img src=x onerror=alert(1)&gt;"`},
		{`<math><mtext><table><mglyph><svg><desc><style><img src=x onerror=alert(1)>`, `"&lt;img src=x onerror=alert(1)&gt;"`},
		{`<math><mtext><table><malignmark><svg><desc><style><img src=x onerror=alert(1)>`, `"&lt;img src=x onerror=alert(1)&gt;"`},
		{`<svg><foreignObject><style>a < b && c</style></foreignObject></svg>`, `"a < b && c"`},
		{`<math><annotation-xml encoding="TEXT/HTML"><style>a < b && c</style></annotation-xml></math>`, `"a < b && c"`},
		{`<math><annotation-xml encoding="application/xhtml+xml"><style>a < b && c</style></annotation-xml></math>`, `"a < b && c"`},
	} {
		t.Run(tt.source, func(t *testing.T) {
			doc, err := Parse(t.Context(), tt.source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), Schema{Selector: "style", Type: "inner_html"})
			if err != nil || !sameJSON(got, tt.want) {
				t.Fatalf("got=%s err=%v want=%s", got, err, tt.want)
			}
		})
	}
}
