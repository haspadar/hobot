package hobot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTMLScalarsAcrossSources(t *testing.T) {
	const source = `<article class="corner-premium"><img><img><a href="/item?id=first&amp;%69d=last%2Bvalue+here"></a></article><article><a href="?id="></a></article>`
	const selections = `{"records":{"type":"html_value","schema":{"selector":"article","all":true,"type":"object","fields":{"count":{"selector":"img","type":"count"},"premium":{"xpath":"self::*[contains(@class,\"corner-premium\")]","type":"exists"},"id":{"selector":"a","type":"query_param","attribute":"href","param":"id"},"missing":{"selector":"aside","type":"exists"}}}}}`
	const want = `[{"count":2,"id":"last+value here","missing":false,"premium":true},{"count":0,"id":"","missing":false,"premium":false}]`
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
				response = extractRequest(t, handler, `{"html":`+string(encoded)+`,"results":`+selections+`}`)
			} else {
				if mode == "browser" {
					browser := NewBrowserFetcher(browserExecutable(t), false)
					defer browser.Close()
					handler.Browser = browser
				}
				response = postOperation(t, handler, fmt.Sprintf(`{"mode":%q,"request":{"url":%q},"results":%s}`, mode, fixture.URL, selections))
			}
			var result struct{ Results map[string]json.RawMessage }
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || string(result.Results["records"]) != want || bytes.Contains(response.Body.Bytes(), []byte(`"body"`)) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
		})
	}
}

func TestHTMLScalarErrorsAreAtomic(t *testing.T) {
	for _, tc := range []struct {
		name, html, schema string
		status             int
	}{
		{"invalid count", `<a></a>`, `{"selector":"a","type":"count","all":true}`, 400},
		{"missing param option", `<a></a>`, `{"selector":"a","type":"query_param","attribute":"href"}`, 400},
		{"malformed query", `<a href="?id=first"></a><a href="?id=%zz"></a>`, `{"selector":"a","type":"query_param","attribute":"href","param":"id","all":true}`, 422},
		{"required absence", `<a href="?x=1"></a>`, `{"selector":"a","type":"query_param","attribute":"href","param":"id","required":true}`, 422},
	} {
		t.Run(tc.name, func(t *testing.T) {
			encoded, _ := json.Marshal(tc.html)
			response := extractRequest(t, &FetchHandler{}, `{"html":`+string(encoded)+`,"results":{"a":{"type":"html_value","schema":{"type":"count","selector":"a"}},"z":{"type":"html_value","schema":`+tc.schema+`}}}`)
			if response.Code != tc.status || strings.Contains(response.Body.String(), `"results"`) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
		})
	}
}
