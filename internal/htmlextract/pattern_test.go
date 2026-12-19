package htmlextract

import (
	"strings"
	"testing"
)

func TestTextPatterns(t *testing.T) {
	for _, tt := range []struct {
		name, source string
		schema       Schema
		want         string
	}{
		{"preserve whitespace", `<p>A  B <br>C &nbsp; Town</p>`, Schema{Selector: "p", BRNewline: true, PreserveWhitespace: true}, `"A  B \nC   Town"`},
		{"raw whitespace", "<p> A\tB\nC </p>", Schema{Selector: "p", Pattern: `^A\tB\nC$`}, `"A\tB\nC"`},
		{"single script", `<script>x="a.jpg";</script>`, Schema{Selector: "script", Pattern: `"([a-z]+\.jpg)"`, Group: 1}, `"a.jpg"`},
		{"br only", `<div><p>A</p><p>B<br>C</p></div>`, Schema{Selector: "div", BRNewline: true}, `"AB\nC"`},
		{"spaced remove", `<p>A<b>B</b>noise C</p>`, Schema{Selector: "p", Type: "spaced_text", RemovePattern: "noise"}, `"A B   C"`},
		{"split", `<p>a,b,c</p>`, Schema{Selector: "p", Split: ","}, `["a","b","c"]`},
		{"remove split", `<p>a17,b23</p>`, Schema{Selector: "p", RemovePattern: `[0-9]+`, Split: ","}, `["a ","b "]`},
		{"absent split", `<p>a</p>`, Schema{Selector: "aside", Split: ","}, `[]`},
		{"match all script", `<script>x="a.jpg"; y="b.jpg"</script>`, Schema{Selector: "script", Pattern: `"([a-z]+\.jpg)"`, Group: 1, MatchAll: true}, `["a.jpg","b.jpg"]`},
		{"range", `<h2>Title</h2>A<b>B</b><br>C<h2>Next</h2>bad`, Schema{Selector: "h2", StopBefore: "h2,hr", BRNewline: true}, `"AB\nC"`},
		{"anchors", `<p>id:17</p>`, Schema{Selector: "p", Pattern: `^id:(\d+)$`, Group: 1}, `"17"`},
		{"first match", `<p>17 23</p>`, Schema{Selector: "p", Pattern: `\d+`}, `"17"`},
		{"absent", `<p>no</p>`, Schema{Selector: "p", Pattern: `\d+`, Required: true}, `null`},
		{"optional capture", `<p>a</p>`, Schema{Selector: "p", Pattern: `a(b)?`, Group: 1}, `null`},
		{"empty capture", `<p>a</p>`, Schema{Selector: "p", Pattern: `a(b*)`, Group: 1}, `""`},
		{"filtered list", `<p>no</p><p>id:17</p><p>id:23</p>`, Schema{Selector: "p", All: true, Pattern: `^id:(\d+)$`, Group: 1}, `["17","23"]`},
		{"empty list", `<p>no</p>`, Schema{Selector: "p", All: true, Pattern: `\d+`}, `[]`},
		{"attribute", `<a href="/item/17">x</a>`, Schema{Selector: "a", Type: "attr", Attribute: "href", Pattern: `/item/(\d+)`, Group: 1}, `"17"`},
		{"exclude", `<p>A<b>B</b><i>x</i><br>C<br><br>D</p>`, Schema{Selector: "p", Exclude: "i", BRNewline: true}, `"AB\nC\n\nD"`},
		{"legacy", `<p>A<b>B</b><br>C</p>`, Schema{Selector: "p"}, `"ABC"`},
		{"line pattern", `<p>A<b>B</b><br>C<i>bad</i></p>`, Schema{Selector: "p", BRNewline: true, Exclude: "i", Pattern: `(?m)^C$`}, `"C"`},
		{"spaced", `<p>A<b>B</b><i>bad</i></p>`, Schema{Selector: "p", Type: "spaced_text", Exclude: "i", Pattern: `^A (B)$`, Group: 1}, `"B"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(t.Context(), tt.source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), tt.schema)
			if err != nil || string(got) != tt.want {
				t.Fatalf("got %s, error %v, want %s", got, err, tt.want)
			}
		})
	}
}

func TestInvalidTextPatterns(t *testing.T) {
	for _, s := range []Schema{
		{Pattern: "("}, {Pattern: `(?=a)`}, {Pattern: "a", Group: -1}, {Pattern: "a", Group: 1}, {Group: 1},
		{Type: "int", Pattern: "a"}, {Type: "attr", Attribute: "x", BRNewline: true},
		{Type: "spaced_text", BRNewline: true}, {Pattern: strings.Repeat("a", 1025)},
		{Pattern: `(?:a{100}){100}`},
	} {
		if err := Validate(s); err == nil {
			t.Fatalf("accepted %+v", s)
		}
	}
}

func TestTextPatternWorkLimit(t *testing.T) {
	doc, err := Parse(t.Context(), `<p>`+strings.Repeat("a", 20000)+`</p>`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = doc.Read(t.Context(), Schema{Selector: "p", Pattern: `a{1000}`})
	if err == nil || !strings.Contains(err.Error(), "work units") {
		t.Fatalf("error %v", err)
	}
}

func TestTextCollectionValidation(t *testing.T) {
	for _, s := range []Schema{
		{All: true, Split: ","}, {Type: "attr", Attribute: "x", Split: ","}, {MatchAll: true},
		{Pattern: "a", MatchAll: true, All: true}, {Pattern: "a", MatchAll: true, Split: ","},
		{Pattern: "a", MatchAll: true, RemovePattern: "b"}, {RemovePattern: "("}, {Split: strings.Repeat("x", 129)},
	} {
		if err := Validate(s); err == nil {
			t.Fatalf("accepted %+v", s)
		}
	}
}

func TestTextParagraphsAndScope(t *testing.T) {
	doc, err := Parse(t.Context(), `<article><h2>Title</h2><p>A<b>B</b></p><p>C<br>D</p><hr>bad</article><article>outside</article>`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Read(t.Context(), Schema{Selector: "article", Type: "object", Fields: map[string]Schema{"v": {Selector: "h2", StopBefore: "hr", BRNewline: true}}})
	if err != nil || string(got) != `{"v":"\nAB\n\nC\nD\n"}` {
		t.Fatalf("%s %v", got, err)
	}
}

func TestTextCollectionLimits(t *testing.T) {
	for _, s := range []Schema{{Selector: "p", Split: ","}, {Selector: "p", Pattern: "a", MatchAll: true}} {
		doc, err := Parse(t.Context(), "<p>"+strings.Repeat("a,", 10001)+"</p>")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.Read(t.Context(), s); err == nil {
			t.Fatalf("accepted %+v", s)
		}
	}
}

func TestSpacedTextLegacyOutputBudget(t *testing.T) {
	source := "<p>" + strings.Repeat("a", 3<<20) + "</p>"
	doc, err := Parse(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	value, err := doc.Read(t.Context(), Schema{Selector: "p", Type: "spaced_text"})
	if err != nil || len(value) != (3<<20)+2 {
		t.Fatalf("length=%d error=%v", len(value), err)
	}
}
