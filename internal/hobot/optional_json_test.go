package hobot

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOptionalJSONValues(t *testing.T) {
	for _, tc := range []struct {
		name, body, pointer, option string
		status                      int
		want                        string
	}{
		{"data", `{"data":[1]}`, "/errors", `true`, 200, "null"},
		{"errors", `{"errors":[2]}`, "/data", `true`, 200, "null"},
		{"present", `{"data":false}`, "/data", `true`, 200, "false"},
		{"null", `{"data":null}`, "/data", `true`, 200, "null"},
		{"huge index", `{"data":[]}`, "/data/999999999999999999999999999999", `true`, 200, "null"},
		{"array absent", `{"data":[]}`, "/data/0", `true`, 200, "null"},
		{"strict false", `{}`, "/data", `false`, 502, ""},
		{"strict default", `{}`, "/data", ``, 502, ""},
		{"scalar", `{"data":1}`, "/data/x", `true`, 502, ""},
		{"bad index", `{"data":[]}`, "/data/01", `true`, 502, ""},
		{"invalid json", `{`, "/data", `true`, 502, ""},
		{"duplicate", `{"x":1,"x":2}`, "/data", `true`, 502, ""},
		{"bad pointer", `{}`, "/~2", `true`, 400, ""},
		{"null option", `{}`, "/data", `null`, 400, ""},
		{"bad type", `{}`, "/data", `"true"`, 400, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls++; _, _ = io.WriteString(w, tc.body) }))
			defer source.Close()
			option := ""
			if tc.option != "" {
				option = `,"optional":` + tc.option
			}
			response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, `{"request":{"url":"`+source.URL+`"},"results":{"value":{"type":"json_value","pointer":"`+tc.pointer+`"`+option+`}}}`)
			if response.Code != tc.status {
				t.Fatalf("HTTP %d: %s", response.Code, response.Body)
			}
			if tc.status == 200 {
				result := decodeResult(t, response)
				if string(result.Results["value"]) != tc.want || calls != 1 || result.Body != "" {
					t.Fatalf("result=%+v calls=%d", result, calls)
				}
			}
		})
	}
}

func TestOptionalRejectsOtherSelections(t *testing.T) {
	for _, value := range []string{"true", "false"} {
		response := postOperation(t, &FetchHandler{}, `{"mode":"browser","request":{"url":"http://127.0.0.1/"},"results":{"value":{"type":"html","optional":`+value+`}}}`)
		if response.Code != 400 || !strings.Contains(response.Body.String(), "optional") {
			t.Fatalf("HTTP %d: %s", response.Code, response.Body)
		}
	}
}

func TestBrowserOptionalAndRegex(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<html><head><script id="state" type="application/json">{"data":[1]}</script><style>/* img2.jpg */</style></head><body><!-- img3.jpg --><script>document.body.append('img4.jpg')</script></body></html>`)
	}))
	defer source.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	result := decodeResult(t, postOperation(t, &FetchHandler{Browser: browser}, `{"mode":"browser","request":{"url":"`+source.URL+`"},"results":{"errors":{"type":"json_value","selector":"#state","pointer":"/errors","optional":true},"gallery":{"type":"regex_matches","pattern":"img[234][.]jpg"}}}`))
	if string(result.Results["errors"]) != "null" || string(result.Results["gallery"]) != `["img2.jpg","img3.jpg","img4.jpg","img4.jpg"]` {
		t.Fatalf("results=%s", result.Results)
	}
}

func TestOptionalAlternativeFieldsShareOneRequest(t *testing.T) {
	for _, body := range []string{`{"data":[1]}`, `{"errors":[2]}`} {
		t.Run(body, func(t *testing.T) {
			calls := 0
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls++; _, _ = io.WriteString(w, body) }))
			defer source.Close()
			result := decodeResult(t, postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, `{"request":{"url":"`+source.URL+`"},"results":{"data":{"type":"json_value","pointer":"/data","optional":true},"errors":{"type":"json_value","pointer":"/errors","optional":true}}}`))
			expected := `{"data":[1],"errors":null}`
			if strings.Contains(body, "errors") {
				expected = `{"data":null,"errors":[2]}`
			}
			actual, err := json.Marshal(result.Results)
			if err != nil || string(actual) != expected || calls != 1 || result.Body != "" {
				t.Fatalf("results=%s calls=%d error=%v", actual, calls, err)
			}
		})
	}
}

func TestJSONValueHTMLTextPaths(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"full_profile":{"profile":{"tx":"<p>One</p><p>Two</p>"},"id":9007199254740993}}`)
	}))
	defer source.Close()
	result := decodeResult(t, postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, `{"request":{"url":"`+source.URL+`"},"results":{"data":{"type":"json_value","pointer":"/full_profile","html_text_paths":["/profile/tx"]}}}`))
	if string(result.Results["data"]) != `{"id":9007199254740993,"profile":{"tx":"One Two"}}` {
		t.Fatalf("results=%s", result.Results)
	}
}
