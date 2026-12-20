package htmlextract

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestHTMLTextValues(t *testing.T) {
	for _, tc := range []struct{ name, source, path, want string }{
		{"nested", `{"profile":{"tx":"A<b>B</b>&amp; C"},"id":9007199254740993}`, "/profile/tx", `{"id":9007199254740993,"profile":{"tx":"A B \u0026 C"}}`},
		{"wildcard", `{"reviews":[{"r":"<p>One</p><p>Two</p>"},{"r":null},{}]}`, "/reviews/*/r", `{"reviews":[{"r":"One Two"},{"r":null},{}]}`},
		{"missing", `{"profile":{}}`, "/profile/tx", `{"profile":{}}`},
		{"null parent", `{"profile":null}`, "/profile/tx", `{"profile":null}`},
		{"inert", `"A<script>bad()</script><style>bad</style><!--bad--><template>bad</template>B"`, "", `"A B"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := HTMLTextValues(t.Context(), json.RawMessage(tc.source), []string{tc.path})
			if err != nil || string(got) != tc.want {
				t.Fatalf("got %s error=%v", got, err)
			}
		})
	}
}

func TestHTMLTextValuesRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		source string
		paths  []string
	}{
		{`{"x":3}`, []string{"/x"}}, {`{"x":3}`, []string{"/x/y"}}, {`{"x":{}}`, []string{"/x/*"}}, {`[]`, []string{"/01"}}, {`{}`, []string{"/~2"}}, {`{}`, []string{"/x", "/x"}}, {`{}`, make([]string, 17)}, {`{"x":1,"x":2}`, []string{"/x"}},
		{`"` + strings.Repeat("a", MaxSource+1) + `"`, []string{""}},
	} {
		if _, err := HTMLTextValues(t.Context(), json.RawMessage(tc.source), tc.paths); err == nil {
			t.Fatalf("accepted %.60s paths=%v", tc.source, tc.paths)
		}
	}
}

func TestJSONScriptHTMLTextPaths(t *testing.T) {
	doc, err := Parse(t.Context(), `<script id="state" type="application/json">{"full":{"tx":"<p>One</p><p>Two</p>","id":7}}</script>`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.Read(t.Context(), Schema{Selector: "#state", Type: "json_script", Pointer: "/full", HTMLTextPaths: []string{"/tx"}})
	if err != nil || string(got) != `{"id":7,"tx":"One Two"}` {
		t.Fatalf("got %s error=%v", got, err)
	}
}

func TestHTMLTextValuesBudgets(t *testing.T) {
	for _, tc := range []struct{ source, path string }{
		{`[` + strings.Repeat(`"x",`, 1024) + `"x"]`, "/*"},
		{`"` + strings.Repeat(`<b>x</b>`, 26000) + `"`, ""},
	} {
		if _, err := HTMLTextValues(t.Context(), json.RawMessage(tc.source), []string{tc.path}); err == nil {
			t.Fatal("accepted excessive work")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := HTMLTextValues(ctx, json.RawMessage(`"x"`), []string{""}); err == nil {
		t.Fatal("accepted canceled context")
	}
}
