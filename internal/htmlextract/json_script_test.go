package htmlextract

import (
	"testing"
)

func TestJSONScript(t *testing.T) {
	for _, tc := range []struct {
		name, source, pointer, kind, want string
		fail                              bool
	}{
		{"tokens", `<script id="state">{"props":{"model":{"age":23.0,"empty":{},"list":[],"text":"&amp;"}}}</script>`, "/props/model", "object", `{"age":23.0,"empty":{},"list":[],"text":"\u0026amp;"}`, false},
		{"malformed", `<script>{"model":{},}</script>`, "/model", "object", "", true},
		{"trailing", `<script>{"model":{}}; alert(1)</script>`, "/model", "object", "", true},
		{"missing", `<script>{}</script>`, "/model", "object", "", true},
		{"array", `<script>{"model":[]}</script>`, "/model", "object", "", true},
		{"not script", `<div>{"model":{}}</div>`, "/model", "object", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Parse(t.Context(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			value, err := doc.Read(t.Context(), Schema{Selector: "script,div", Type: "json_script", Pointer: tc.pointer, ValueType: tc.kind, Required: true})
			if tc.fail {
				if err == nil {
					t.Fatalf("expected failure, got %s", value)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			raw := value
			if string(raw) != tc.want {
				t.Fatalf("got %s, want %s", raw, tc.want)
			}
		})
	}
}

func TestJSONScriptOptions(t *testing.T) {
	for _, schema := range []Schema{
		{Type: "json_script", Assignment: "state"}, {Type: "json_script", SearchAll: true},
		{Type: "json_script", Attribute: "src"}, {Type: "json_script", Pointer: "bad"},
		{Type: "json_script", ValueType: "array", ItemsType: "bad"},
	} {
		if err := Validate(schema); err == nil {
			t.Fatalf("accepted incompatible schema %+v", schema)
		}
	}
}
