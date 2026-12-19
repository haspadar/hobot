package htmlextract

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestXPathTemplates(t *testing.T) {
	const source = `<main><h3> Introduction </h3><div>First</div><div>Second</div><h1>Ada<span class="is_online">!</span></h1><h1>Bea</h1><table><tr><th>Title</th></tr><tr><td>17</td></tr></table><div class="other info extra"><h2>Details</h2></div><div><b>Age</b><i>23</i></div><section><p>A</p><p>B</p></section><section><p>C</p><p>D</p></section></main>`
	for _, tt := range []struct{ path, want string }{
		{`//h3[normalize-space(.)="Introduction"]/following-sibling::div[1]`, `"First"`},
		{`//h1[span[contains(@class,"is_online")]]`, `"Ada!"`},
		{`//tr[td]`, `"17"`},
		{`//div[contains(concat(" ",normalize-space(@class)," ")," info ")]/h2`, `"Details"`},
		{`//b[normalize-space(.)="Age"]/../i`, `"23"`},
		{`//section/p[1]`, `"A"`},
		{`//section/p[last()]`, `"B"`},
		{`//section/p[position()=2]`, `"B"`},
		{`//p[not(preceding-sibling::p)]`, `"A"`},
		{`//p[starts-with(.,"D") and count(../p)=2]`, `"D"`},
		{`//p[boolean(@missing) or false()]`, `null`},
		{`//p[true()]`, `"A"`},
	} {
		t.Run(tt.path, func(t *testing.T) {
			d, err := Parse(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Read(t.Context(), Schema{XPath: tt.path})
			if err != nil || string(got) != tt.want {
				t.Fatalf("got=%s err=%v want=%s", got, err, tt.want)
			}
		})
	}
}

func TestXPathMixedNestedRecords(t *testing.T) {
	const source = `<main><article><h2>Ada</h2><div><b>Age</b><i>17</i></div><a href=" /ada ">Open</a></article><article><h2>Bea</h2><div><b>Age</b><i>-9</i></div></article></main>`
	d, err := Parse(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	schema := Schema{XPath: "//article", All: true, Type: "object", Fields: map[string]Schema{
		"name":   {Selector: "h2", Required: true},
		"detail": {Selector: "div", Type: "object", Fields: map[string]Schema{"age": {XPath: `.//b[.="Age"]/../i`, Type: "int", Required: true}}},
		"url":    {XPath: ".//a", Type: "attr", Attribute: "href"},
	}}
	got, err := d.Read(t.Context(), schema)
	if err != nil || string(got) != `[{"detail":{"age":17},"name":"Ada","url":" /ada "},{"detail":{"age":-9},"name":"Bea","url":null}]` {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestXPathRecordIsolation(t *testing.T) {
	const source = `<main><h2>Outside</h2><article><h2>Ada</h2></article><article><h2>Bea</h2></article></main>`
	for _, tt := range []struct{ path, want string }{
		{`//h2`, `[{"v":["Ada"]},{"v":["Bea"]}]`},
		{`/h2`, `[{"v":["Ada"]},{"v":["Bea"]}]`},
		{`h2/..`, `[{"v":["Ada"]},{"v":["Bea"]}]`},
		{`h2/../../h2`, `[{"v":[]},{"v":[]}]`},
		{`../article/h2`, `[{"v":[]},{"v":[]}]`},
		{`following-sibling::article`, `[{"v":[]},{"v":[]}]`},
		{`preceding-sibling::h2`, `[{"v":[]},{"v":[]}]`},
		{`h2/ancestor::main`, `[{"v":[]},{"v":[]}]`},

		{`h2[../../h2="Outside"]`, `[{"v":[]},{"v":[]}]`},
		{`h2[/h2="Outside"]`, `[{"v":[]},{"v":[]}]`},
	} {
		t.Run(tt.path, func(t *testing.T) {
			d, err := Parse(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Read(t.Context(), Schema{Selector: "article", All: true, Type: "object", Fields: map[string]Schema{"v": {XPath: tt.path, All: true}}})
			if err != nil || string(got) != tt.want {
				t.Fatalf("got=%s err=%v want=%s", got, err, tt.want)
			}
		})
	}
}

func TestXPathOrderAndPositions(t *testing.T) {
	for _, tt := range []struct{ path, want string }{
		{`//p[3]/preceding-sibling::p`, `["A","B"]`},
		{`//p[3]/preceding-sibling::p[1]`, `["B"]`},
		{`//p/parent::div`, `["ABC"]`},
	} {
		t.Run(tt.path, func(t *testing.T) {
			d, err := Parse(t.Context(), `<div><p>A</p><p>B</p><p>C</p></div>`)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Read(t.Context(), Schema{XPath: tt.path, All: true})
			if err != nil || string(got) != tt.want {
				t.Fatalf("got=%s err=%v want=%s", got, err, tt.want)
			}
		})
	}
}

func TestXPathInvalidSchemas(t *testing.T) {
	for _, path := range []string{`//[`, `//div[`, `//div[unknown()]`, `//div[matches(.,"x")]`, `//div[document("https://example.invalid")]`, `//div[$x]`, `//ns:div`, `//div[namespace::x]`, `//div | //p`, `count(//p)`, `//p/@id`, `//p/text()`, `//p/attribute::id`, `//p[.="D"]/preceding::p[1]`, `//p[.="B"]/following::p[1]`, `//p[contains()]`, `//p[contains(.,"x","y")]`, `//p[normalize-space(.,"x")]`, `//p[count()]`, `//p[text("x")]`, `//p[position(1)]`, `//p[concat("x")]`, `//p[1] garbage`, `//p[1 garbage]`, `//p[3]/preceding-sibling::p[position()=1]`, `//p['x]`, strings.Repeat("/", 257)} {
		t.Run(path, func(t *testing.T) {
			if err := Validate(Schema{XPath: path}); err == nil {
				t.Fatal("accepted invalid xpath")
			}
		})
	}
	if err := Validate(Schema{Selector: "p", XPath: "//p"}); err == nil {
		t.Fatal("accepted both selectors")
	}
}

func TestXPathMissingAndConversionErrors(t *testing.T) {
	for _, schema := range []Schema{
		{XPath: "//absent", Required: true}, {XPath: "//absent", All: true, Required: true},
		{XPath: "//p", Type: "attr", Attribute: "id", Required: true}, {XPath: "//p", Type: "int"},
	} {
		d, err := Parse(t.Context(), "<p>bad</p>")
		if err != nil {
			t.Fatal(err)
		}
		got, err := d.Read(t.Context(), schema)
		if err == nil || got != nil {
			t.Fatalf("got=%s err=%v", got, err)
		}
	}
}

func TestXPathStringValueAndKnownWhitespaceDeviation(t *testing.T) {
	d, err := Parse(t.Context(), "<p> A\u00a0<b>B</b><script>C</script></p>")
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Read(t.Context(), Schema{XPath: `//p[normalize-space(.)="A BC"]`})
	// The engine normalizes Unicode space in predicates, while XPath 1.0 specifies XML S.
	// Predicate string-value includes scripts; extracted text still excludes them.
	if err != nil || string(got) != `"A B"` {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestXPathSharedBudget(t *testing.T) {
	d, err := Parse(t.Context(), `<p>A</p>`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Read(t.Context(), Schema{Selector: "p"}); err != nil {
		t.Fatal(err)
	}
	d.work = maxWork - 1
	got, err := d.Read(t.Context(), Schema{XPath: "//p"})
	if err == nil || got != nil || !strings.Contains(err.Error(), "work units") {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestXPathExpensivePredicatesAreBounded(t *testing.T) {
	d, err := Parse(t.Context(), `<main>`+strings.Repeat(`<p>x</p>`, 1800)+`</main>`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Read(t.Context(), Schema{XPath: `//p[count(../p)>0]`, All: true})
	if err == nil || got != nil || !strings.Contains(err.Error(), "work units") {
		t.Fatalf("got=%s err=%v work=%d", got, err, d.work)
	}
}

func TestXPathCancellation(t *testing.T) {
	d, err := Parse(t.Context(), `<p>A</p>`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, err := d.Read(ctx, Schema{XPath: "//p"})
	if !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

// Cancel deterministically during evaluation, rather than racing a fast query.
type xpathCancelContext struct {
	context.Context
	cancel context.CancelFunc
	checks int
}

func (c *xpathCancelContext) Err() error {
	c.checks++
	if c.checks == 30 {
		c.cancel()
	}
	return c.Context.Err()
}
func TestXPathCancelsDuringTraversal(t *testing.T) {
	d, err := Parse(t.Context(), `<main>`+strings.Repeat(`<p>x</p>`, 100)+`</main>`)
	if err != nil {
		t.Fatal(err)
	}
	base, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := &xpathCancelContext{Context: base, cancel: cancel}
	got, err := d.Read(ctx, Schema{XPath: `//p[count(../p)>0]`, All: true})
	if !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("got=%s err=%v checks=%d", got, err, ctx.checks)
	}
}

func TestXPathStringValueChargesBytes(t *testing.T) {
	for _, path := range []string{`//p[contains(.,"x")]`, `//p[contains(text(),"x")]`} {
		t.Run(path, func(t *testing.T) {
			d, err := Parse(t.Context(), `<p>`+strings.Repeat("x", 64*1024)+`</p>`)
			if err != nil {
				t.Fatal(err)
			}
			d.work = maxWork - 1024
			got, err := d.Read(t.Context(), Schema{XPath: path})
			if err == nil || got != nil || !strings.Contains(err.Error(), "work units") {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
}

func TestXPathNonElementResultFails(t *testing.T) {
	d, err := Parse(t.Context(), "<p>x</p>")
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Read(t.Context(), Schema{XPath: `/html/..`})
	if err == nil || got != nil || !strings.Contains(err.Error(), "select elements") {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestXPathPerContextPositions(t *testing.T) {
	const source = "<html><body><section><p>A</p><p>B</p><p>C</p></section><section><p>D</p><p>E</p></section></body></html>\n"
	for _, tt := range []struct{ path, want string }{
		{"//p[1]", "[\"A\",\"D\"]"},
		{"//p[last()]", "[\"C\",\"E\"]"},
		{"//p[position()=2]", "[\"B\",\"E\"]"},
		{"//p[2]", "[\"B\",\"E\"]"},
		{"//section/p[1]", "[\"A\",\"D\"]"},
		{"//p[.=\"A\"]/following-sibling::p[1]", "[\"B\"]"},
		{"//p[.=\"C\"]/preceding-sibling::p[1]", "[\"B\"]"},
		{"//p[.=\"B\"]/../p[2]", "[\"B\"]"},
		{"//p[.=\"B\"]/ancestor::section[1]", "[\"ABC\"]"},
		{"//p[not(@class)]", "[\"A\",\"B\",\"C\",\"D\",\"E\"]"},
		{"//section[count(p)=2]", "[\"DE\"]"},
	} {
		t.Run(tt.path, func(t *testing.T) {
			d, err := Parse(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Read(t.Context(), Schema{XPath: tt.path, All: true})
			if err != nil || string(got) != tt.want {
				t.Fatalf("got=%s err=%v want=%s", got, err, tt.want)
			}
		})
	}
}

func TestXPathOmitsDoctypeFromDataModel(t *testing.T) {
	d, err := Parse(t.Context(), "<!doctype html><html><body><p>x</p></body></html>")
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Read(t.Context(), Schema{XPath: `//p[count(/node())=1]`})
	if err != nil || string(got) != `"x"` {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestLongXPathBound(t *testing.T) {
	expression := "//div[@class='" + strings.Repeat("a", 300) + "']"
	if err := Validate(Schema{XPath: expression}); err != nil {
		t.Fatal(err)
	}
	if err := Validate(Schema{XPath: strings.Repeat("a", 1025)}); err == nil {
		t.Fatal("oversized XPath accepted")
	}
}
