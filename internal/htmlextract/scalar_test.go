package htmlextract

import (
	"context"
	"strings"
	"testing"
)

func TestSelectionScalars(t *testing.T) {
	const source = `<article class="corner-premium"><img><img></article><article><img></article>`
	for _, tc := range []struct {
		name   string
		schema Schema
		want   string
	}{
		{"count full unique CSS set", Schema{Selector: "img, img", Type: "count"}, `3`},
		{"count XPath", Schema{XPath: "//img", Type: "count"}, `3`},
		{"count missing", Schema{Selector: "aside", Type: "count"}, `0`},
		{"exists present", Schema{Selector: "img", Type: "exists"}, `true`},
		{"required count present", Schema{Selector: "img", Type: "count", Required: true}, `3`},
		{"required exists present", Schema{Selector: "img", Type: "exists", Required: true}, `true`},
		{"exists missing", Schema{XPath: "//aside", Type: "exists"}, `false`},
		{"isolated record", Schema{Selector: "article", All: true, Type: "object", Fields: map[string]Schema{
			"premium": {XPath: `self::*[contains(@class,"corner-premium")]`, Type: "exists"},
			"photos":  {Selector: "img", Type: "count"},
			"self":    {Type: "count"},
			"outside": {XPath: "../article", Type: "count"},
		}}, `[{"outside":0,"photos":2,"premium":true,"self":1},{"outside":0,"photos":1,"premium":false,"self":1}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Parse(t.Context(), source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), tc.schema)
			if err != nil || !sameJSON(got, tc.want) {
				t.Fatalf("got=%s err=%v want=%s", got, err, tc.want)
			}
		})
	}
}

func TestQueryParameterValues(t *testing.T) {
	for _, tc := range []struct {
		name, html, param, want string
		all, required           bool
	}{
		{"relative decoded duplicate", `<a href="/item?id=first&amp;%69d=last%2Bvalue+here#id=ignored">x</a>`, "id", `"last+value here"`, false, false},
		{"absolute unicode", `<a href="https://example.invalid/?%D0%BA=%D0%BC">x</a>`, "к", `"м"`, false, false},
		{"decoded key", `<a href="?a+b=yes">x</a>`, "a b", `"yes"`, false, false},
		{"decode once", `<a href="?id=%252B%26amp%3B">x</a>`, "id", `"%2B&amp;"`, false, false},
		{"case sensitive", `<a href="?ID=wrong">x</a>`, "id", `null`, false, false},
		{"fragment ignored", `<a href="/item#?id=wrong">x</a>`, "id", `null`, false, false},
		{"missing element", `<p>x</p>`, "id", `null`, false, false},
		{"missing attribute", `<a>x</a>`, "id", `null`, false, false},
		{"missing parameter", `<a href="?other=17">x</a>`, "id", `null`, false, false},
		{"empty attribute", `<a href="">x</a>`, "id", `null`, false, false},
		{"empty required value", `<a href="?id=">x</a>`, "id", `""`, false, true},
		{"bare parameter", `<a href="?id">x</a>`, "id", `""`, false, false},
		{"last empty", `<a href="?id=first&amp;id=">x</a>`, "id", `""`, false, false},
		{"arrays retain nulls", `<a href="?id=A"></a><a></a><a href="?id="></a><a href="?x=B"></a>`, "id", `["A",null,"",null]`, true, false},
		{"missing array", `<p>x</p>`, "id", `[]`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Parse(t.Context(), tc.html)
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), Schema{Selector: "a", Type: "query_param", Attribute: "href", Param: tc.param, All: tc.all, Required: tc.required})
			if err != nil || !sameJSON(got, tc.want) {
				t.Fatalf("got=%s err=%v want=%s", got, err, tc.want)
			}
		})
	}
}

func TestScalarSchemaValidation(t *testing.T) {
	for _, s := range []Schema{
		{Type: "count", All: true}, {Type: "exists", All: true}, {Type: "count", Attribute: "href"}, {Type: "exists", Fields: map[string]Schema{"x": {}}},
		{Type: "query_param", Param: "id"}, {Type: "query_param", Attribute: "href"}, {Type: "query_param", Attribute: "href", Param: strings.Repeat("a", 129)},
		{Type: "query_param", Attribute: strings.Repeat("a", 129), Param: "id"}, {Type: "text", Param: "id"}, {Type: "object", Param: "id", Fields: map[string]Schema{"x": {}}},
	} {
		if err := Validate(s); err == nil {
			t.Errorf("accepted %+v", s)
		}
	}
	for _, kind := range []string{"count", "exists", "query_param"} {
		for _, option := range []Schema{
			{Pattern: "x"}, {Group: 1}, {Split: ","}, {RemovePattern: "x"}, {MatchAll: true}, {BRNewline: true}, {PreserveWhitespace: true},
			{Exclude: "p"}, {StopBefore: "p"}, {Assignment: "state"}, {SearchAll: true}, {Pointer: "/x"}, {ValueType: "string"}, {ItemsType: "string"},
			{Wrapper: "json_parse_stringify"}, {Declaration: "let"}, {HTMLTextPaths: []string{"/x"}},
		} {
			option.Type = kind
			if kind == "query_param" {
				option.Attribute = "href"
				option.Param = "id"
			}
			if err := Validate(option); err == nil {
				t.Errorf("accepted %+v", option)
			}
		}
	}
}

func TestScalarFailures(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		schema       Schema
		message      string
	}{
		{"required count", "", Schema{Selector: "a", Type: "count", Required: true}, "required element"},
		{"required exists", "", Schema{Selector: "a", Type: "exists", Required: true}, "required element"},
		{"required parameter", `<a href="?x=1"></a>`, Schema{Selector: "a", Type: "query_param", Attribute: "href", Param: "id", Required: true}, "required URL parameter"},
		{"required attribute", `<a></a>`, Schema{Selector: "a", Type: "query_param", Attribute: "href", Param: "id", Required: true}, "required attribute"},
		{"required element", "", Schema{Selector: "a", Type: "query_param", Attribute: "href", Param: "id", Required: true}, "required element"},
		{"invalid URL", `<a href="http://[bad/?id=1"></a>`, Schema{Selector: "a", Type: "query_param", Attribute: "href", Param: "id"}, "invalid query_param URL"},
		{"invalid escape", `<a href="?id=%zz"></a>`, Schema{Selector: "a", Type: "query_param", Attribute: "href", Param: "id"}, "invalid query_param query"},
		{"invalid unrelated query", `<a href="?id=good&amp;bad=%zz"></a>`, Schema{Selector: "a", Type: "query_param", Attribute: "href", Param: "id"}, "invalid query_param query"},
		{"semicolon", `<a href="?id=1;id=2"></a>`, Schema{Selector: "a", Type: "query_param", Attribute: "href", Param: "id"}, "invalid query_param query"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Parse(t.Context(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(t.Context(), tc.schema)
			if err == nil || got != nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("got=%s err=%v", got, err)
			}
		})
	}
}

func TestScalarWorkAndCancellation(t *testing.T) {
	for _, s := range []Schema{{Selector: "a", Type: "count"}, {Selector: "a", Type: "exists"}, {Selector: "a", Type: "query_param", Attribute: "href", Param: "id"}} {
		for _, cancel := range []bool{false, true} {
			doc, err := Parse(t.Context(), `<a href="?id=17"></a>`)
			if err != nil {
				t.Fatal(err)
			}
			ctx, stop := context.WithCancel(t.Context())
			if cancel {
				stop()
			} else {
				doc.work = maxWork
			}
			got, err := doc.Read(ctx, s)
			stop()
			if err == nil || got != nil {
				t.Fatalf("schema=%+v cancel=%v got=%s err=%v", s, cancel, got, err)
			}
		}
	}
}
