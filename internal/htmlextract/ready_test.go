package htmlextract

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestReadyValues(t *testing.T) {
	cases := []struct {
		name, source string
		schema       Schema
		want         string
	}{
		{"range", `<section>Earlier</section><div class="start"><span class="ad">Ad</span>One<br>Two<script>bad()</script>&lt;3<div>Three</div></div><div>Four</div><section>Stop</section>`, Schema{Selector: ".start", Type: "spaced_text", Exclude: ".ad", StopBefore: "section"}, `"One Two \u003c3 Three Four"`},
		{"text exclude", `<p>foo<span class=x>drop</span><b>bar</b></p>`, Schema{Selector: "p", Type: "text", Exclude: ".x"}, `"foobar"`},
		{"inline", `<div>A<b>B</b>C&lt;b&gt;D&lt;/b&gt;&nbsp;E</div>`, Schema{Selector: "div", Type: "spaced_text"}, `"A B C\u003cb\u003eD\u003c/b\u003e E"`},
		{"nested scope", `<article><div>One</div>Two</article>Outside<section>Stop</section>`, Schema{Selector: "article", Type: "object", Fields: map[string]Schema{"bio": {Selector: "div", Type: "spaced_text", StopBefore: "section"}}}, `{"bio":"One Two"}`},
		{"missing", `<div></div>`, Schema{Selector: "p", Type: "spaced_text"}, `null`},
		{"empty", `<div></div>`, Schema{Selector: "div", Type: "spaced_text"}, `""`},
		{"assignment", `<script>window.labels={}; window.data = {"name":"A\"B","gallery":[{"src":"/a}b"}]} || {};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}, `{"name":"A\"B","gallery":[{"src":"/a}b"}]}`},

		{"quoted and commented decoys", `<script>// window.data={"wrong":1};
 /* window.data={"wrong":2}; */ const decoy='window.data={"wrong":3};'; window.data={"name":"Lia\\Nora","gallery":[]};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", Pointer: "/name", ValueType: "string"}, `"Lia\\Nora"`},
		{"gallery pointer", `<script>window.data={"name":"Nora","extra":"ignored","gallery":[]};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", Pointer: "/gallery", ValueType: "array", ItemsType: "object"}, `[]`},
		{"two records", `<article><div>One</div>Tail</article><article><div>Two</div>End</article>`, Schema{Selector: "article", All: true, Type: "object", Fields: map[string]Schema{"bio": {Selector: "div", Type: "spaced_text", StopBefore: "section"}}}, `[{"bio":"One Tail"},{"bio":"Two End"}]`},

		{"multiple scripts", `<script>// window.data is assigned below</script><script>window.data={"name":"Nora"};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", Pointer: "/name", SearchAll: true}, `"Nora"`},
		{"empty array", `<script>window.data=[];</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}, `[]`},
		{"regex call after state", `<script>window.data={"name":"Lia","gallery":[]} || {}; window.loaded=function(img){img.className=img.className.replace(/\bloading\b/, '');};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", Pointer: "/name"}, `"Lia"`},
		{"regex argument decoy", `<script>run( /* inert */ /[;/]window.data={"wrong":1};\//gi); window.data={"name":"Lia"};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", Pointer: "/name"}, `"Lia"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Parse(context.Background(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(context.Background(), tc.schema)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestReadyFailures(t *testing.T) {
	cases := []struct {
		name, source string
		schema       Schema
	}{
		{"unterminated string after state", `<script>window.data={};const x='</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"repeated assignment", `<script>window.data={};window.data={};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"malformed duplicate", `<script>window.data={};window.data={bad};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"comment only", `<script>/* window.data={}; */</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"string only", `<script>'window.data={};'</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"gallery object", `<script>window.data={"gallery":{}};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", Pointer: "/gallery", ValueType: "array"}},
		{"gallery array item", `<script>window.data={"gallery":[[]]};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", Pointer: "/gallery", ValueType: "array", ItemsType: "object"}},
		{"missing pointer", `<script>window.data={};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", Pointer: "/gallery"}},
		{"unsupported ASI", "<script>run()\nwindow.data={};</script>", Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"duplicate scripts", `<script>window.data={};</script><script>window.data={};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", SearchAll: true}},
		{"malformed second script", `<script>window.data={};</script><script>window.data={bad};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", SearchAll: true}},
		{"unsupported second script", "<script>window.data={};</script><script>run()\nwindow.data={};</script>", Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data", SearchAll: true}},
		{"regex decoy", `<script>const r=/;window.data={"name":"Wrong"};/;</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"template interpolation", "<script>const text = `before ${`nested;window.data={};`} after`;</script>", Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"missing assignment", `<script>window.other={}</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"identifier boundary", `<script>otherwindow.data={}</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"javascript object", `<script>window.data={name:'Nora'}</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"invalid suffix", `<script>window.data={} + run()</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"not script", `<div>window.data={}</div>`, Schema{Selector: "div", Type: "json_assignment", Assignment: "window.data"}},
		{"regex argument only", `<script>run(/;window.data={};/);</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"duplicate after regex", `<script>window.data={};run(/\bloading\b/);window.data={bad};</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"unterminated regex", `<script>window.data={};run(/missing);</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"regex newline", "<script>window.data={};run(/one\ntwo/);</script>", Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"regex escaped newline", "<script>window.data={};run(/one\\\ntwo/);</script>", Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"division after state", `<script>window.data={};run(value / 2);</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"nested regex statement", `<script>run(/x/;window.data={"wrong":1};);</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"nested function assignment", `<script>function run(){;window.data={};}</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"nested array assignment", `<script>const items=[;window.data={};];</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"nested duplicate", `<script>window.data={};run(/x/;window.data={};);</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"mismatched delimiters", `<script>window.data={};run(];</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"unclosed delimiter", `<script>window.data={};run(</script>`, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"}},
		{"required", `<div></div>`, Schema{Selector: "p", Type: "spaced_text", Required: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Parse(context.Background(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = doc.Read(context.Background(), tc.schema); err == nil {
				t.Fatal("expected failure")
			}
		})
	}
}

func TestReadyValidation(t *testing.T) {
	cases := []Schema{
		{Type: "text", Assignment: "data"}, {Type: "int", Exclude: "p"}, {Type: "inner_html", StopBefore: "p"},
		{Type: "json_assignment"}, {Type: "json_assignment", Assignment: "run()"}, {Type: "json_assignment", Assignment: "data", Attribute: "src"},
		{Type: "json_assignment", Assignment: "data", Fields: map[string]Schema{"a": {}}},
		{Type: "spaced_text", Exclude: "p:hover"}, {Type: "spaced_text", StopBefore: "p:hover"},
	}
	for _, schema := range cases {
		if Validate(schema) == nil {
			t.Fatalf("accepted %+v", schema)
		}
	}
}

func TestReadyBudgetAndCancellation(t *testing.T) {
	doc, err := Parse(context.Background(), `<div>`+strings.Repeat("a", 100)+`</div>`)
	if err != nil {
		t.Fatal(err)
	}
	doc.work = maxWork
	if _, err = doc.Read(context.Background(), Schema{Selector: "div", Type: "spaced_text"}); err == nil {
		t.Fatal("work limit ignored")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = doc.Read(ctx, Schema{Selector: "div", Type: "spaced_text"}); err == nil {
		t.Fatal("cancellation ignored")
	}
}

// Cancel deterministically during scanning, after DOM selection has completed.
type scanCancelContext struct {
	context.Context
	checks int
}

func (c *scanCancelContext) Err() error {
	c.checks++
	if c.checks > 40 {
		return context.Canceled
	}
	return nil
}
func TestReadyAssignmentScanCancellation(t *testing.T) {
	for _, carrier := range []string{"/*%s*/", "//%s\n", "const x='%s';", "run(/%s/);"} {
		t.Run(carrier, func(t *testing.T) {
			source := "<script>window.data={};" + fmt.Sprintf(carrier, strings.Repeat("a", 128<<10)) + "</script>"
			doc, err := Parse(context.Background(), source)
			if err != nil {
				t.Fatal(err)
			}
			_, err = doc.Read(&scanCancelContext{Context: context.Background()}, Schema{Selector: "script", Type: "json_assignment", Assignment: "window.data"})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("got %v, want cancellation during scan", err)
			}
		})
	}
}
