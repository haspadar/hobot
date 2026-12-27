package hobot

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExcludeXPathAcrossSources(t *testing.T) {
	const source = `<div class="comment-text"> <p>Drop<b>all</b></p>Bare <b>inline</b><p>Later</p></div><div class="comment-text">Bare<p>Keep</p><i>tail</i></div>`
	const results = `{"clean":{"type":"html_value","schema":{"selector":".comment-text","type":"spaced_text","all":true,"exclude_xpath":"./p[not(@*)][not(preceding-sibling::node()[normalize-space(.)!=\"\"])]"}},"original":{"type":"html_value","schema":{"selector":".comment-text","type":"text"}},"plain":{"type":"html_value","schema":{"xpath":"//div","exclude_xpath":".//p","pattern":"^Bare inline$"}}}`
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, source)
	}))
	defer fixture.Close()
	for _, mode := range []string{"offline", "plain", "browser"} {
		t.Run(mode, func(t *testing.T) {
			handler := &FetchHandler{Plain: &PlainFetcher{}}
			var response *httptest.ResponseRecorder
			if mode == "offline" {
				encoded, _ := json.Marshal(source)
				response = extractRequest(t, handler, `{"html":`+string(encoded)+`,"results":`+results+`}`)
			} else {
				if mode == "browser" {
					browser := NewBrowserFetcher(browserExecutable(t), false)
					defer browser.Close()
					handler.Browser = browser
				}
				response = postOperation(t, handler, fmt.Sprintf(`{"mode":%q,"request":{"url":%q},"results":%s}`, mode, fixture.URL, results))
			}
			var got struct{ Results map[string]json.RawMessage }
			if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || len(got.Results) != 3 || string(got.Results["clean"]) != `["Bare inline Later","Bare Keep tail"]` || string(got.Results["original"]) != `"DropallBare inlineLater"` || string(got.Results["plain"]) != `"Bare inline"` || strings.Contains(response.Body.String(), `"body"`) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
		})
	}
}

func TestExcludeXPathInvalidRequests(t *testing.T) {
	for _, schema := range []string{
		`{"exclude":"p","exclude_xpath":"p"}`, `{"type":"inner_html","exclude_xpath":"p"}`,
		`{"exclude_xpath":".//p/text()"}`, `{"exclude_xpath":"count(.//p)"}`,
	} {
		results := `{"v":{"type":"html_value","schema":` + schema + `}}`
		offline := extractRequest(t, &FetchHandler{}, `{"html":"<p>A</p>","results":`+results+`}`)
		if offline.Code != http.StatusBadRequest {
			t.Fatalf("offline %d %s", offline.Code, offline.Body)
		}
		fetched := postOperation(t, &FetchHandler{}, `{"request":{"url":"http://127.0.0.1:1"},"results":`+results+`}`)
		if fetched.Code != http.StatusBadRequest {
			t.Fatalf("fetch %d %s", fetched.Code, fetched.Body)
		}
	}
}
