package htmlextract

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestReadHTMLValues(t *testing.T) {
	const source = `<main><article class="product"><h2> Red <b>pear</b> &amp; plum <script>bad()</script></h2><i class="price"> 17 </i><a href=" /fruit?a=1&amp;b=2 ">Buy</a><img src="p.jpg"><span class="tag">fresh</span><span class="tag">local</span></article><article class="product"><h2>Fig</h2><i class="price">-9</i></article><p class="empty"></p><a id="empty" href=""></a></main>`
	tests := []struct {
		name   string
		schema Schema
		want   string
	}{
		{"text", Schema{Selector: "h2"}, `"Red pear & plum"`},
		{"text list", Schema{Selector: "h2", All: true}, `["Red pear & plum","Fig"]`},
		{"relative object", Schema{Selector: ".product", All: true, Type: "object", Fields: map[string]Schema{
			"name": {Selector: "h2"}, "price": {Selector: ".price", Type: "int"}, "url": {Selector: "a", Type: "attr", Attribute: "href"}, "tags": {Selector: ".tag", All: true},
		}}, `[{"name":"Red pear & plum","price":17,"tags":["fresh","local"],"url":" /fruit?a=1&b=2 "},{"name":"Fig","price":-9,"tags":[],"url":null}]`},
		{"missing", Schema{Selector: "aside"}, `null`},
		{"missing list", Schema{Selector: "aside", All: true}, `[]`},
		{"empty text", Schema{Selector: ".empty", Required: true}, `""`},
		{"empty attribute", Schema{Selector: "#empty", Type: "attr", Attribute: "href", Required: true}, `""`},
		{"missing attr", Schema{Selector: "h2", Type: "attr", Attribute: "title"}, `null`},
		{"current node", Schema{Selector: ".product", Type: "object", Fields: map[string]Schema{"kind": {Type: "attr", Attribute: "class"}}}, `{"kind":"product"}`},
		{"child", Schema{Selector: "main > article > h2", All: true}, `["Red pear & plum","Fig"]`},
		{"adjacent", Schema{Selector: "h2 + i", Type: "int", All: true}, `[17,-9]`},
		{"siblings", Schema{Selector: "h2 ~ span", All: true}, `["fresh","local"]`},
		{"groups stable unique", Schema{Selector: ".tag, h2, .tag", All: true}, `["Red pear & plum","fresh","local","Fig"]`},
		{"attribute selector", Schema{Selector: `a[href=" /fruit?a=1&b=2 "]`}, `"Buy"`},
		{"no scope escape", Schema{Selector: "article", All: true, Type: "object", Fields: map[string]Schema{"v": {Selector: "main h2"}}}, `[{"v":null},{"v":null}]`},
	}
	for _, tt := range tests {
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

func TestReadIntegers(t *testing.T) {
	for _, tt := range []struct{ source, want string }{
		{"0", "0"}, {"+7", "7"}, {" 0017 ", "17"}, {"-9223372036854775808", "-9223372036854775808"}, {"9223372036854775807", "9223372036854775807"},
	} {
		t.Run(tt.source, func(t *testing.T) {
			doc, err := Parse(t.Context(), `<b n="`+tt.source+`">unused</b>`)
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), Schema{Selector: "b", Type: "int", Attribute: "n"})
			if err != nil || !sameJSON(got, tt.want) {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
	for _, source := range []string{"", "1.2", "1,200", "17 EUR", "1_000", "0xff", "9223372036854775808", "-9223372036854775809"} {
		t.Run("invalid "+source, func(t *testing.T) {
			doc, err := Parse(t.Context(), "<b>"+source+"</b>")
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), Schema{Selector: "b", Type: "int"})
			if err == nil || got != nil {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
}

func TestRequiredErrorsHavePaths(t *testing.T) {
	for _, tt := range []struct {
		field Schema
		want  string
	}{
		{Schema{Selector: "a", Required: true}, "$.items[0].value: required element missing"},
		{Schema{Type: "attr", Attribute: "src", Required: true}, `$.items[0].value: required attribute "src" missing`},
		{Schema{Selector: "a", All: true, Required: true}, "$.items[0].value: required element missing"},
	} {
		t.Run(tt.want, func(t *testing.T) {
			doc, err := Parse(t.Context(), "<p>pear</p>")
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), Schema{Type: "object", Fields: map[string]Schema{"items": {Selector: "p", All: true, Type: "object", Fields: map[string]Schema{"value": tt.field}}}})
			if got != nil || err == nil || err.Error() != tt.want {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
}

func TestSchemaValidation(t *testing.T) {
	for _, s := range []Schema{
		{Type: "unknown"}, {Type: "object"}, {Type: "text", Attribute: "src"}, {Type: "attr"}, {Fields: map[string]Schema{"x": {}}},
		{Type: "object", Fields: map[string]Schema{"": {}}}, {Selector: "["}, {Selector: "p:"}, {Selector: "p:first-child"}, {Selector: "p >"}, {Selector: "> p"}, {Selector: "p,,b"},
		{Selector: "p + ~ b"}, {Selector: "p\\q"}, {Selector: strings.Repeat("p", 257)},
		{Selector: strings.Repeat("p ", 17)}, {Selector: strings.Repeat("p,", 8) + "b"}, {Type: "attr", Attribute: strings.Repeat("a", 129)},
	} {
		if err := Validate(s); err == nil {
			t.Errorf("accepted %+v", s)
		}
	}
	deep := Schema{}
	for range 8 {
		deep = Schema{Type: "object", Fields: map[string]Schema{"n": deep}}
	}
	if err := Validate(deep); err == nil {
		t.Error("accepted deep schema")
	}
	wide := Schema{Type: "object", Fields: map[string]Schema{}}
	for i := range 128 {
		wide.Fields[strings.Repeat("a", i/64+1)+string(rune('A'+i%64))] = Schema{}
	}
	if err := Validate(wide); err == nil {
		t.Error("accepted wide schema")
	}
}

func TestSourceBounds(t *testing.T) {
	for _, source := range []string{strings.Repeat("x", MaxSource+1), strings.Repeat("<b></b>", 25001), strings.Repeat("<div>", 257)} {
		if _, err := Parse(t.Context(), source); err == nil {
			t.Error("accepted oversized source")
		}
	}
}

func TestDocumentSharedOutputAndWorkBounds(t *testing.T) {
	doc, err := Parse(t.Context(), "<p>"+strings.Repeat("x", MaxOutput/2)+"</p>")
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Read(t.Context(), Schema{Type: "object", Fields: map[string]Schema{"a": {Selector: "p"}, "b": {Selector: "p"}}})
	if err == nil || got != nil {
		t.Fatalf("output=%d err=%v", len(got), err)
	}
	doc, err = Parse(t.Context(), strings.Repeat("<p>x</p>", 1000))
	if err != nil {
		t.Fatal(err)
	}
	schema := Schema{Selector: "p", All: true}
	for range 1000 {
		_, err = doc.Read(t.Context(), schema)
		if err != nil {
			break
		}
	}
	if err == nil || !strings.Contains(err.Error(), "work units") {
		t.Fatalf("work bound error=%v", err)
	}
}

func TestCanceledExtraction(t *testing.T) {
	doc, err := Parse(t.Context(), "<p>pear</p>")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Parse(ctx, "<b>"); !errors.Is(err, context.Canceled) {
		t.Fatalf("parse error=%v", err)
	}
	if _, err := doc.Read(ctx, Schema{Selector: "p"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("read error=%v", err)
	}
}

func TestHTMLRecoveryAndInertText(t *testing.T) {
	doc, err := Parse(t.Context(), `<p>pear &amp; fig<style>bad</style><script>fetch('https://invalid')</script><template>hidden</template><b> ripe`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Read(t.Context(), Schema{Selector: "p"})
	if err != nil || !sameJSON(got, `"pear & fig ripe"`) {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func FuzzExtraction(f *testing.F) {
	for _, seed := range []string{"<p>pear</p>", "<table><b>x", `<img src="x">`, strings.Repeat("<div>", 260)} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) > 8192 {
			t.Skip()
		}
		doc, err := Parse(t.Context(), source)
		if err != nil {
			return
		}
		_, _ = doc.Read(t.Context(), Schema{Selector: "p, img[src]", All: true})
	})
}

func sameJSON(got []byte, want string) bool {
	var actual, expected any
	if json.Unmarshal(got, &actual) != nil || json.Unmarshal([]byte(want), &expected) != nil {
		return false
	}
	return reflect.DeepEqual(actual, expected)
}
