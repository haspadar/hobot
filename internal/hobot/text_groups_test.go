package hobot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func groupRequest(texts []string, patterns map[string]string) string {
	results := make(namedSelections, len(patterns))
	for name, pattern := range patterns {
		results[name] = ResultSelection{Type: "regex_groups", Pattern: pattern}
	}
	wire, _ := json.Marshal(struct {
		Texts   []string        `json:"texts"`
		Results namedSelections `json:"results"`
	}{texts, results})
	return string(wire)
}

func TestOfflineTextGroups(t *testing.T) {
	for _, tt := range []struct {
		name, pattern, want string
		texts               []string
	}{
		{"saved images", `/([0-9]+)/([^/]+)\.jpg$`, `[["12","ab"],null]`, []string{"/img/12/ab.jpg", "other"}},
		{"first only", `([0-9]+)`, `[["12"]]`, []string{"a12b34"}},
		{"empty array", `(a)`, `[]`, []string{}},
		{"optional captures", `^(a)?()$`, `[[null,""],["a",""]]`, []string{"", "a"}},
		{"named and nested", `(?P<outer>(x)(y))`, `[["xy","x","y"]]`, []string{"xy"}},
		{"literal source", `^(.*)$`, `[[" <b>&amp;\tЖ</b> "]]`, []string{" <b>&amp;\tЖ</b> "}},
		{"Unicode indices", `(Ж)(猫)`, `[["Ж","猫"]]`, []string{"Ж猫"}},
		{"boundary assertions", `\b(id)\b`, `[["id"],null]`, []string{"an id here", "identity"}},
		{"multiline anchor", `(?m)^(id)$`, `[["id"]]`, []string{"a\nid\nb"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := extractRequest(t, &FetchHandler{}, groupRequest(tt.texts, map[string]string{"parts": tt.pattern}))
			var actual, want any
			if err := json.Unmarshal(response.Body.Bytes(), &actual); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(`{"results":{"parts":`+tt.want+`}}`), &want); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || !reflect.DeepEqual(actual, want) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
		})
	}
}

func TestOfflineTextGroupsMultipleSelections(t *testing.T) {
	response := extractRequest(t, &FetchHandler{}, groupRequest([]string{"a12", "b"}, map[string]string{"digits": `([0-9]+)`, "letters": `([a-z])`}))
	if response.Code != 200 || strings.TrimSpace(response.Body.String()) != `{"results":{"digits":[["12"],null],"letters":[["a"],["b"]]}}` {
		t.Fatalf("HTTP=%d %s", response.Code, response.Body)
	}
}

func TestOfflineTextGroupsRejectsInvalidRequests(t *testing.T) {
	for _, wire := range []string{
		`{"texts":null,"results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`,
		`{"texts":"a","results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`,
		`{"texts":[null],"results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`,
		`{"texts":[7],"results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`,
		`{"texts":[{}],"results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`,
		`{"texts":[],"html":"","results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`,
		`{"texts":[],"html_max_nodes":1,"results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`,
		`{"texts":[]}`, `{"texts":[],"results":{}}`,
		`{"texts":[],"results":{"x":{"type":"html_value","schema":{}}}}`,
		`{"texts":[],"results":{"x":{"type":"regex_groups","pattern":"(a)","unknown":1}}}`,
		`{"texts":[],"unknown":1,"results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`,
		`{"texts":[],"results":null}`,
		`{"texts":[],"results":{"x":{"type":"regex_groups","pattern":"(a)"}}} {}`,
	} {
		t.Run(wire, func(t *testing.T) {
			response := extractRequest(t, &FetchHandler{}, wire)
			if response.Code != 400 || strings.Contains(response.Body.String(), `"results"`) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
		})
	}
}

func TestOfflineTextGroupsRejectsSelectionOptions(t *testing.T) {
	for _, option := range []string{
		`"schema":{}`, `"xml_schema":{}`, `"pointer":""`, `"optional":false`,
		`"selector":"p"`, `"from":"saved"`, `"html_text_paths":[]`,
		`"selector":""`, `"schema":null`, `"xml_schema":null`, `"pointer":null`,
		`"optional":null`, `"from":""`, `"html_text_paths":null`,
	} {
		response := extractRequest(t, &FetchHandler{}, `{"texts":[],"results":{"x":{"type":"regex_groups","pattern":"(a)",`+option+`}}}`)
		if response.Code != 400 {
			t.Fatalf("%s: HTTP=%d %s", option, response.Code, response.Body)
		}
	}
}

func TestOfflineTextGroupsPatternAndNameLimits(t *testing.T) {
	for _, pattern := range []string{"", "a", "[", `(a)\1`, `(?=a)(a)`, strings.Repeat("a", 1024) + "(b)", `((ab){1000}){2}`, `((abcdefghij){1000})`} {
		response := extractRequest(t, &FetchHandler{}, groupRequest([]string{}, map[string]string{"x": pattern}))
		if response.Code != 400 {
			t.Fatalf("pattern %q: HTTP=%d %s", pattern, response.Code, response.Body)
		}
	}
	for _, name := range []string{"", strings.Repeat("x", 65), strings.Repeat("Ж", 33)} {
		response := extractRequest(t, &FetchHandler{}, groupRequest([]string{}, map[string]string{name: "(a)"}))
		if response.Code != 400 {
			t.Fatalf("name %q: HTTP=%d %s", name, response.Code, response.Body)
		}
	}
}

func TestOfflineTextGroupsCountLimits(t *testing.T) {
	for _, count := range []int{8, 9} {
		patterns := make(map[string]string, count)
		for i := range count {
			patterns[fmt.Sprint(i)] = "(a)"
		}
		response := extractRequest(t, &FetchHandler{}, groupRequest([]string{}, patterns))
		want := 200
		if count == 9 {
			want = 400
		}
		if response.Code != want {
			t.Fatalf("results=%d: HTTP=%d %s", count, response.Code, response.Body)
		}
	}
	for _, count := range []int{maxTextInputs, maxTextInputs + 1} {
		response := extractRequest(t, &FetchHandler{}, groupRequest(make([]string, count), map[string]string{"x": "(a)"}))
		want := 200
		if count > maxTextInputs {
			want = 400
		}
		if response.Code != want {
			t.Fatalf("inputs=%d: HTTP=%d %s", count, response.Code, response.Body)
		}
	}
}

func TestOfflineTextGroupsRejectsOtherEndpoints(t *testing.T) {
	for _, mode := range []string{"plain", "browser"} {
		response := postOperation(t, &FetchHandler{}, `{"mode":"`+mode+`","request":{"url":"http://127.0.0.1:1"},"results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`)
		if response.Code != 400 {
			t.Fatalf("%s HTTP=%d %s", mode, response.Code, response.Body)
		}
	}
	response := extractRequest(t, &FetchHandler{}, `{"html":"a","results":{"x":{"type":"regex_groups","pattern":"(a)"}}}`)
	if response.Code != 400 {
		t.Fatalf("HTML HTTP=%d %s", response.Code, response.Body)
	}
}

func TestOfflineTextGroupsLimitsAreAtomic(t *testing.T) {
	for _, tt := range []struct {
		name     string
		texts    []string
		patterns map[string]string
		status   int
	}{
		{"source", []string{strings.Repeat("a", maxOutput/2), strings.Repeat("b", maxOutput/2+1)}, map[string]string{"x": `(a)`}, 413},
		{"shared work", []string{strings.Repeat("x", 600000)}, map[string]string{"a": `(x)`, "b": `(x)`, "c": `(x)`, "d": `(x)`}, 422},
		{"aggregate output", []string{strings.Repeat("<", 400000)}, map[string]string{"a": `(.*)`, "b": `(.*)`}, 422},
		{"escaped output", []string{strings.Repeat("<", 100000)}, map[string]string{"a": strings.Repeat(`(`, 8) + `.*` + strings.Repeat(`)`, 8)}, 422},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := extractRequest(t, &FetchHandler{}, groupRequest(tt.texts, tt.patterns))
			if response.Code != tt.status || tt.status != 200 && strings.Contains(response.Body.String(), `"results"`) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
		})
	}
}

func TestOfflineTextGroupsSharesAdmission(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	response := extractRequest(t, &FetchHandler{slots: slots}, groupRequest([]string{"a"}, map[string]string{"x": "(a)"}))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("HTTP=%d %s", response.Code, response.Body)
	}
}

func TestTextGroupsCancellation(t *testing.T) {
	pattern, err := compileGroupPattern("(a)")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	budget := maxTextWork
	_, err = readTextGroups(ctx, []string{"a"}, pattern, &budget)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestTextGroupsReaderBudgetDiscardsProvisionalMatch(t *testing.T) {
	pattern, err := compileGroupPattern("(a+)$")
	if err != nil {
		t.Fatal(err)
	}
	budget := pattern.cost * 2
	value, err := readTextGroups(context.Background(), []string{"aaaa"}, pattern, &budget)
	if err == nil || value != nil {
		t.Fatalf("value=%s err=%v", value, err)
	}
}

func TestOfflineTextGroupsRequestLimit(t *testing.T) {
	wire := groupRequest([]string{}, map[string]string{"x": "(a)"}) + strings.Repeat(" ", maxExtractInput)
	response := extractRequest(t, &FetchHandler{}, wire)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("HTTP=%d %s", response.Code, response.Body)
	}
}

func TestTextInputSourceByteBoundary(t *testing.T) {
	for _, size := range []int{maxOutput, maxOutput + 1} {
		wire, _ := json.Marshal([]string{strings.Repeat("Ж", size/2), strings.Repeat("x", size%2)})
		texts, got, err := decodeTextInputs(wire)
		if size == maxOutput && (err != nil || len(texts) != 2 || got != size) {
			t.Fatalf("boundary size=%d inputs=%d err=%v", got, len(texts), err)
		}
		if size > maxOutput {
			var limit *http.MaxBytesError
			if !errors.As(err, &limit) {
				t.Fatalf("overflow err=%v", err)
			}
		}
	}
}

type cancellingGroupContext struct {
	context.Context
	remaining int
}

func (c *cancellingGroupContext) Err() error {
	c.remaining--
	if c.remaining <= 0 {
		return context.Canceled
	}
	return nil
}

func TestTextGroupsCancellationDuringMatching(t *testing.T) {
	pattern, err := compileGroupPattern("(a+)$")
	if err != nil {
		t.Fatal(err)
	}
	ctx := &cancellingGroupContext{Context: context.Background(), remaining: 16}
	budget := maxTextWork
	value, err := readTextGroups(ctx, []string{strings.Repeat("a", 1000)}, pattern, &budget)
	if !errors.Is(err, context.Canceled) || value != nil {
		t.Fatalf("value=%s err=%v", value, err)
	}
}

func TestOfflineTextGroupsSavedImageBatch(t *testing.T) {
	texts := make([]string, maxTextInputs)
	for i := range texts {
		texts[i] = "/img/12/ab.jpg"
	}
	response := extractRequest(t, &FetchHandler{}, groupRequest(texts, map[string]string{"parts": `/([0-9]+)/([^/]+)\.jpg$`}))
	if response.Code != 200 {
		t.Fatalf("HTTP=%d %s", response.Code, response.Body)
	}
	var result struct{ Results map[string][][]string }
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Results["parts"]) != maxTextInputs {
		t.Fatalf("items=%d", len(result.Results["parts"]))
	}
	for i, groups := range result.Results["parts"] {
		if !reflect.DeepEqual(groups, []string{"12", "ab"}) {
			t.Fatalf("item %d: %v", i, groups)
		}
	}
}

func BenchmarkOfflineTextGroups(b *testing.B) {
	for _, count := range []int{100, 10000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			texts := make([]string, count)
			for i := range texts {
				texts[i] = "/img/12/ab.jpg"
			}
			wire := groupRequest(texts, map[string]string{"parts": `/([0-9]+)/([^/]+)\.jpg$`})
			handler := &FetchHandler{}
			b.ReportAllocs()
			for b.Loop() {
				request := httptest.NewRequest(http.MethodPost, "/extract", strings.NewReader(wire))
				request.Header.Set("Content-Type", "application/json")
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				if response.Code != 200 {
					b.Fatalf("HTTP=%d %s", response.Code, response.Body)
				}
			}
		})
	}
}
