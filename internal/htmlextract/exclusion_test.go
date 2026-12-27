package htmlextract

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const leadingParagraphXPath = `./p[not(@*)][not(preceding-sibling::node()[normalize-space(.)!=""])]`

func TestExcludeXPathText(t *testing.T) {
	for _, tc := range []struct{ name, source, kind, path, want string }{
		{"leading paragraph", `<div> \n<p>Drop<b>all</b></p>Bare <b>inline</b><p>Later</p></div>`, "spaced_text", leadingParagraphXPath, `"Bare inline Later"`},
		{"bare text first", `<div>Bare<p>Keep</p><b>inline</b></div>`, "spaced_text", leadingParagraphXPath, `"Bare Keep inline"`},
		{"inline first", `<div><b>inline</b><p>Keep</p></div>`, "spaced_text", leadingParagraphXPath, `"inline Keep"`},
		{"paragraph attributes", `<div><p class=x>Keep</p><p>Later</p></div>`, "spaced_text", leadingParagraphXPath, `"Keep Later"`},
		{"text concatenation", `<div>A<i>Drop</i><b>B</b></div>`, "text", ".//i", `"AB"`},
		{"default text", `<div>A<i>Drop</i>B</div>`, "", ".//i", `"AB"`},
		{"absent exclusion", `<div>A<b>B</b></div>`, "text", ".//i", `"AB"`},
		{"root stays", `<div>A<b>B</b></div>`, "text", ".", `"AB"`},
		{"root via parent stays", `<div>A<b>B</b></div>`, "text", "b/..", `"AB"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := strings.ReplaceAll(tc.source, `\n`, "\n")
			d, err := Parse(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Read(t.Context(), Schema{Selector: "div", Type: tc.kind, ExcludeXPath: tc.path})
			if err != nil || string(got) != tc.want {
				t.Fatalf("got=%s err=%v want=%s", got, err, tc.want)
			}
		})
	}
}

func TestExcludeXPathIsolation(t *testing.T) {
	const source = `<main><p>Outside</p><div><p>A</p><b>B</b></div><div><p>C</p><b>D</b></div></main>`
	for _, path := range []string{`../p`, `following-sibling::div/p`, `preceding-sibling::p`, `.//p[ancestor::main]`, `.//p[../../p="Outside"]`, `.//p[/p="Outside"]`} {
		t.Run(path, func(t *testing.T) {
			d, err := Parse(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Read(t.Context(), Schema{Selector: "div", All: true, ExcludeXPath: path})
			if err != nil || string(got) != `["AB","CD"]` {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
}

func TestExcludeXPathSharedDOM(t *testing.T) {
	d, err := Parse(t.Context(), `<div><p>A</p><b>B</b></div>`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Read(t.Context(), Schema{Selector: "div", Type: "object", Fields: map[string]Schema{
		"a": {ExcludeXPath: "//p"}, "b": {},
	}})
	if err != nil || string(got) != `{"a":"B","b":"AB"}` {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestExcludeXPathValidation(t *testing.T) {
	for _, schema := range []Schema{
		{Exclude: "p", ExcludeXPath: "p"}, {Type: "attr", Attribute: "id", ExcludeXPath: "p"},
		{Type: "int", ExcludeXPath: "p"}, {Type: "inner_html", ExcludeXPath: "p"},
		{Type: "object", Fields: map[string]Schema{"x": {}}, ExcludeXPath: "p"},
		{Type: "json_script", ExcludeXPath: "p"}, {Type: "json_assignment", Assignment: "a", ExcludeXPath: "p"},
		{ExcludeXPath: "//["}, {ExcludeXPath: "count(.//p)"}, {ExcludeXPath: ".//p/text()"},
		{ExcludeXPath: ".//p/@id"}, {ExcludeXPath: `.//p[document("https://example.invalid")]`},
		{ExcludeXPath: strings.Repeat("a", 1025)},
	} {
		if err := Validate(schema); err == nil {
			t.Fatalf("accepted %+v", schema)
		}
	}
}

func TestExcludeXPathBudgets(t *testing.T) {
	for _, kind := range []string{"text", "spaced_text"} {
		t.Run(kind, func(t *testing.T) {
			d, err := Parse(t.Context(), `<div>`+strings.Repeat(`<p>x</p>`, 1800)+`</div>`)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Read(t.Context(), Schema{Selector: "div", Type: kind, ExcludeXPath: `.//p[count(../p)>0]`})
			if err == nil || got != nil || !strings.Contains(err.Error(), "work units") {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
}

func TestExcludeXPathCancellation(t *testing.T) {
	d, err := Parse(t.Context(), `<div>`+strings.Repeat(`<p>x</p>`, 100)+`</div>`)
	if err != nil {
		t.Fatal(err)
	}
	base, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx := &xpathCancelContext{Context: base, cancel: cancel}
	got, err := d.Read(ctx, Schema{Selector: "div", ExcludeXPath: `.//p[count(../p)>0]`})
	if !errors.Is(err, context.Canceled) || got != nil {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestExcludeXPathRange(t *testing.T) {
	for _, tc := range []struct{ kind, want string }{{"text", `"Outside"`}, {"spaced_text", `"B Outside"`}} {
		d, err := Parse(t.Context(), `<div class=start><p>Drop</p><b>B</b></div><p>Outside</p><section>Stop</section>`)
		if err != nil {
			t.Fatal(err)
		}
		got, err := d.Read(t.Context(), Schema{Selector: ".start", Type: tc.kind, ExcludeXPath: "//p", StopBefore: "section"})
		if err != nil || string(got) != tc.want {
			t.Fatalf("kind=%s got=%s err=%v", tc.kind, got, err)
		}
	}
}

func TestExcludeXPathOptions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		schema Schema
		want   string
	}{
		{"empty xpath with CSS", Schema{Selector: "div", Exclude: "i"}, `"AB C"`},
		{"line breaks", Schema{Selector: "div", ExcludeXPath: ".//i", BRNewline: true}, `"AB\nC"`},
		{"preserve whitespace", Schema{Selector: "div", ExcludeXPath: ".//i", PreserveWhitespace: true}, `"AB C"`},
		{"pattern after exclusion", Schema{Selector: "div", ExcludeXPath: ".//i", Pattern: "^AB C$"}, `"AB C"`},
		{"everything excluded", Schema{Selector: "div", ExcludeXPath: ".//*", Required: true}, `"A C"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := Parse(t.Context(), `<div>A<i>Drop</i><b>B</b><br> C</div>`)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Read(t.Context(), tc.schema)
			if err != nil || string(got) != tc.want {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
}

func TestExcludeXPathNonElementResult(t *testing.T) {
	d, err := Parse(t.Context(), `<p>A</p>`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := d.Read(t.Context(), Schema{ExcludeXPath: "html/.."})
	if err == nil || got != nil || !strings.Contains(err.Error(), "select elements") {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestExcludeXPathSharedWork(t *testing.T) {
	d, err := Parse(t.Context(), `<div><p>A</p></div>`)
	if err != nil {
		t.Fatal(err)
	}
	d.work = maxWork - 20
	got, err := d.Read(t.Context(), Schema{Selector: "div", ExcludeXPath: ".//p"})
	if err == nil || got != nil || !strings.Contains(err.Error(), "work units") {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestExcludeXPathOutputBudget(t *testing.T) {
	d, err := Parse(t.Context(), `<div>`+strings.Repeat("x", MaxSource/3)+`<i>Drop</i></div>`)
	if err != nil {
		t.Fatal(err)
	}
	field := Schema{Selector: "div", ExcludeXPath: ".//i"}
	got, err := d.Read(t.Context(), Schema{Type: "object", Fields: map[string]Schema{"a": field, "b": field, "c": field, "d": field}})
	if err == nil || got != nil || !strings.Contains(err.Error(), "HTML value exceeds") {
		t.Fatalf("got length=%d err=%v", len(got), err)
	}
}
