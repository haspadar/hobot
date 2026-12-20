package htmlextract

import (
	"context"
	"testing"
)

func TestExplicitCarriers(t *testing.T) {
	for _, tc := range []struct{ name, source, wrapper, declaration, want string }{
		{"roundtrip", `context.locationData = JSON.parse(JSON.stringify({"id":1,"breadcrumbs":[{"name":"A"}]}));`, "json_parse_stringify", "", `{"id":1,"breadcrumbs":[{"name":"A"}]}`},
		{"spacing", "context.locationData=JSON . parse ( JSON . stringify ( [1] ) );", "json_parse_stringify", "", `[1]`},
		{"default", `context.locationData=JSON.parse(JSON.stringify({}));`, "", "", ""},
		{"arguments", `context.locationData=JSON.parse(JSON.stringify({},run()));`, "json_parse_stringify", "", ""},
		{"outer arguments", `context.locationData=JSON.parse(JSON.stringify({}),run());`, "json_parse_stringify", "", ""},
		{"expression", `context.locationData=JSON.parse(JSON.stringify({}))+run();`, "json_parse_stringify", "", ""},
		{"literal", `context.locationData=JSON.parse(JSON.stringify({id:1}));`, "json_parse_stringify", "", ""},
		{"duplicate", `context.locationData=JSON.parse(JSON.stringify({}));context.locationData={bad};`, "json_parse_stringify", "", ""},
		{"across scripts", `context.locationData=JSON.parse(JSON.stringify({}));</script><script>context.locationData=JSON.parse(JSON.stringify({}));`, "json_parse_stringify", "", ""},
		{"let", `let photos = [{"pfile":"a"}]; run();`, "", "let", `[{"pfile":"a"}]`},
		{"default let", `let photos = [];`, "", "", ""},
		{"multiple declarators", `let photos = [], other=1;`, "", "let", ""},
		{"missing semicolon", `let photos = []`, "", "let", ""},
		{"let duplicate", `let photos = [];photos = [];`, "", "let", ""},
		{"let repeat", `let photos = [];let photos = [];`, "", "let", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := "context.locationData"
			if tc.declaration != "" || tc.name == "default let" {
				name = "photos"
			}
			doc, err := Parse(context.Background(), "<script>"+tc.source+"</script>")
			if err != nil {
				t.Fatal(err)
			}
			got, err := doc.Read(context.Background(), Schema{Selector: "script", Type: "json_assignment", Assignment: name, Wrapper: tc.wrapper, Declaration: tc.declaration, SearchAll: true})
			if tc.want == "" {
				if err == nil {
					t.Fatalf("accepted %s", got)
				}
				return
			}
			if err != nil || string(got) != tc.want {
				t.Fatalf("got %s, %v; want %s", got, err, tc.want)
			}
		})
	}
}

func TestInvalidCarrierOptions(t *testing.T) {
	for _, s := range []Schema{{Type: "text", Wrapper: "json_parse_stringify"}, {Type: "json_assignment", Assignment: "a", Wrapper: "eval"}, {Type: "json_script", Declaration: "let"}, {Type: "json_assignment", Assignment: "a.b", Declaration: "let"}, {Type: "json_assignment", Assignment: "a", Declaration: "const"}} {
		if err := Validate(s); err == nil {
			t.Fatalf("accepted %+v", s)
		}
	}
}
