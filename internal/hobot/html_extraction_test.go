package hobot

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/haspadar/hobot/internal/htmlextract"
)

const productsHTML = `<article class="product"><h2>Pear</h2><span class="price">17</span><a href="/pear">Buy</a><img src="pear.jpg"></article>`
const productsResults = `{"products":{"type":"html_value","schema":{"selector":".product","all":true,"type":"object","fields":{"name":{"xpath":".//h2"},"price":{"xpath":".//span[contains(@class,\"price\")]","type":"int"},"url":{"selector":"a","type":"attr","attribute":"href"},"photo":{"selector":"img","type":"attr","attribute":"src"}}}}}`
const productsValue = `[{"name":"Pear","photo":"pear.jpg","price":17,"url":"/pear"}]`

func extractRequest(t *testing.T, handler http.Handler, wire string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/extract", strings.NewReader(wire))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestOfflineAndPlainHTMLExtraction(t *testing.T) {
	encoded, _ := json.Marshal(productsHTML)
	offline := extractRequest(t, &FetchHandler{}, `{"html":`+string(encoded)+`,"results":`+productsResults+`}`)
	if offline.Code != http.StatusOK || strings.TrimSpace(offline.Body.String()) != `{"results":{"products":`+productsValue+`}}` {
		t.Fatalf("HTTP=%d %s", offline.Code, offline.Body)
	}
	for _, gzipBody := range []bool{false, true} {
		t.Run(fmt.Sprint(gzipBody), func(t *testing.T) {
			donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if gzipBody {
					w.Header().Set("Content-Encoding", "gzip")
					writer := gzip.NewWriter(w)
					_, _ = io.WriteString(writer, productsHTML)
					_ = writer.Close()
				} else {
					_, _ = io.WriteString(w, productsHTML)
				}
			}))
			defer donor.Close()
			response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"request":{"url":%q,"headers":{"Accept-Encoding":"gzip"}},"results":%s}`, donor.URL, productsResults))
			result := decodeResult(t, response)
			if result.Body != "" || string(result.Results["products"]) != productsValue || bytes.Contains(response.Body.Bytes(), []byte(`"body"`)) {
				t.Fatalf("result=%+v wire=%s", result, response.Body)
			}
		})
	}
}

func TestHTMLExtractionUsesFinalChainBody(t *testing.T) {
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.SetCookie(w, &http.Cookie{Name: "seen", Value: "yes"})
			_, _ = io.WriteString(w, "not final")
			return
		}
		cookie, err := r.Cookie("seen")
		if err != nil || cookie.Value != "yes" {
			w.WriteHeader(403)
			return
		}
		_, _ = io.WriteString(w, productsHTML)
	}))
	defer donor.Close()
	response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"requests":[{"url":%q},{"url":%q}],"results":%s}`, donor.URL+"/start", donor.URL+"/final", productsResults))
	result := decodeResult(t, response)
	if string(result.Results["products"]) != productsValue {
		t.Fatalf("result=%+v", result)
	}
}

func TestHTMLExtractionRejectsInvalidRequestsBeforeFetching(t *testing.T) {
	var calls atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1) }))
	defer donor.Close()
	for _, extra := range []string{
		`"result":{"type":"html_value","schema":{}}`,
		`"results":{"x":{"type":"html_value"}}`,
		`"results":{"x":{"type":"html_value","pointer":"","schema":{}}}`,
		`"results":{"x":{"type":"html_value","selector":"p","schema":{}}}`,
		`"results":{"x":{"type":"html_value","from":"x","schema":{}}}`,
		`"results":{"x":{"type":"text","schema":{}}}`,
		`"results":{"x":{"type":"html_value","schema":{"selector":"p:first-child"}}}`,
		`"results":{"x":{"type":"html_value","schema":{"unknown":true}}}`,
		`"results":{"x":{"type":"html_value","schema":{"type":"count","all":true}}}`,
		`"results":{"x":{"type":"html_value","schema":{"type":"exists","attribute":"href"}}}`,
		`"results":{"x":{"type":"html_value","schema":{"type":"query_param","attribute":"href"}}}`,
		`"results":{"x":{"type":"html_value","schema":{"xpath":"//["}}}`,
		`"results":{"x":{"type":"html_value","schema":{"selector":"p","xpath":"//p"}}}`,
		`"results":{"x":{"type":"html_value","schema":{"xpath":"//p[document(\"https://example.invalid\")]"}}}`,
		`"body_encoding":"base64","results":` + productsResults,
	} {
		response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"request":{"url":%q},%s}`, donor.URL, extra))
		if response.Code != 400 {
			t.Errorf("%s: HTTP=%d %s", extra, response.Code, response.Body)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("network calls=%d", calls.Load())
	}
}

func TestOfflineErrorsAndNoPartialValues(t *testing.T) {
	for _, tt := range []struct {
		wire    string
		status  int
		message string
	}{
		{`{}`, 400, "html"}, {`{"html":""}`, 400, "html"},
		{`{"html":"","results":{}}`, 400, "html"},
		{`{"html":"","results":{"x":{"type":"json_value","pointer":""}}}`, 400, "html"},
		{`{"html":"","results":{"x":{"type":"html_value","schema":{"selector":"["}}}}`, 400, "selector"},
		{`{"html":"","results":{"x":{"type":"html_value","schema":{}}},"request":{"url":"http://127.0.0.1"}}`, 400, "unknown field"},
		{`{"html":""} {}`, 400, "one JSON"},
		{`{"html":"","results":{"x":{"type":"html_value","schema":{"xpath":"//["}}}}`, 400, "xpath"},
		{`{"html":"","results":{"x":{"type":"html_value","schema":{"selector":"p","xpath":"//p"}}}}`, 400, "mutually exclusive"},
		{`{"html":"<p>bad</p>","results":{"a":{"type":"html_value","schema":{}},"z":{"type":"html_value","schema":{"selector":"p","type":"int"}}}}`, 422, `$.`},
	} {
		t.Run(tt.wire, func(t *testing.T) {
			response := extractRequest(t, &FetchHandler{}, tt.wire)
			if response.Code != tt.status || !strings.Contains(response.Body.String(), strings.TrimSuffix(tt.message, ".")) || strings.Contains(response.Body.String(), `"results"`) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
		})
	}
}

func TestOfflineInputAndSourceLimits(t *testing.T) {
	encoded, _ := json.Marshal(strings.Repeat("x", htmlextract.MaxSource+1))
	response := extractRequest(t, &FetchHandler{}, `{"html":`+string(encoded)+`,"results":`+productsResults+`}`)
	if response.Code != 413 {
		t.Fatalf("source HTTP=%d %s", response.Code, response.Body)
	}
	response = extractRequest(t, &FetchHandler{}, `{"html":"`+strings.Repeat("x", maxExtractInput)+`"}`)
	if response.Code != 413 {
		t.Fatalf("input HTTP=%d %s", response.Code, response.Body)
	}
}

func TestHTMLExtractionKeepsUpstreamRefusalAndRawDefault(t *testing.T) {
	for _, status := range []int{200, 403, 204} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				_, _ = io.WriteString(w, productsHTML)
			}))
			defer donor.Close()
			handler := &FetchHandler{Plain: &PlainFetcher{}}
			raw := decodeResult(t, postOperation(t, handler, fmt.Sprintf(`{"request":{"url":%q}}`, donor.URL)))
			if raw.Status != status || (status != 204 && raw.Body != productsHTML) {
				t.Fatalf("raw=%+v", raw)
			}
			if status != 200 {
				selected := decodeResult(t, postOperation(t, handler, fmt.Sprintf(`{"request":{"url":%q},"results":%s}`, donor.URL, productsResults)))
				if selected.Status != status || selected.Results != nil || selected.Body != raw.Body {
					t.Fatalf("selected=%+v", selected)
				}
			}
		})
	}
}

func TestBrowserExtractsFinalHTMLAfterSteps(t *testing.T) {
	executable := browserExecutable(t)
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<button onclick="document.querySelector('main').innerHTML = '&lt;p&gt;Fig&lt;/p&gt;'">Show</button><main></main><script>window.TextEncoder=function(){throw new Error('page override')}</script>`)
	}))
	defer donor.Close()
	browser := NewBrowserFetcher(executable, false)
	defer browser.Close()
	response := postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","timeout_ms":30000,"request":{"url":%q},"steps":[{"action":"click","selector":"button"},{"action":"wait_for","selector":"main p"}],"results":{"names":{"type":"html_value","schema":{"selector":"main p","all":true}},"again":{"type":"html_value","schema":{"xpath":"//main/p"}}}}`, donor.URL))
	result := decodeResult(t, response)
	if result.Body != "" || string(result.Results["names"]) != `["Fig"]` || string(result.Results["again"]) != `"Fig"` || bytes.Contains(response.Body.Bytes(), []byte(`"body"`)) {
		t.Fatalf("result=%+v wire=%s", result, response.Body)
	}
}

func TestOfflineLargeTrailingWhitespaceReturns413(t *testing.T) {
	response := extractRequest(t, &FetchHandler{}, `{"html":"","results":`+productsResults+`}`+strings.Repeat(" ", maxExtractInput))
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("HTTP=%d %s", response.Code, response.Body)
	}
}

type extractionReadSpy struct{ calls int }

func (r *extractionReadSpy) Read([]byte) (int, error) { r.calls++; return 0, io.EOF }
func (r *extractionReadSpy) Close() error             { return nil }

func TestOfflineRejectsCapacityBeforeReadingBody(t *testing.T) {
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	reader := &extractionReadSpy{}
	request := httptest.NewRequest(http.MethodPost, "/extract", nil)
	request.Body = reader
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	(&FetchHandler{slots: slots}).ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || reader.calls != 0 {
		t.Fatalf("HTTP=%d body reads=%d", response.Code, reader.calls)
	}
}

func TestInnerHTMLAcrossSources(t *testing.T) {
	const markup = `<p>First <a href="/link">link</a><br>next</p><p>Last</p>`
	const source = `<main>` + markup + `</main><aside>outside</aside>`
	const selections = `{"bio":{"type":"html_value","schema":{"selector":"main","type":"inner_html"}}}`
	const want = `<p>First <a href="/link">link</a><br/>next</p><p>Last</p>`
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, source)
	}))
	defer donor.Close()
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
				response = postOperation(t, handler, fmt.Sprintf(`{"mode":%q,"request":{"url":%q},"results":%s}`, mode, donor.URL, selections))
			}
			if response.Code != http.StatusOK {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
			var got struct {
				Results map[string]string `json:"results"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Results["bio"] != want || bytes.Contains(response.Body.Bytes(), []byte(`"body"`)) || strings.Contains(response.Body.String(), "outside") {
				t.Fatalf("response=%s", response.Body)
			}
		})
	}
}

func TestReadyValuesAcrossSources(t *testing.T) {
	const source = `<script>// window.data assigned below</script><script type="text/plain">window.data={"name":"Pear","gallery":[]};</script><section>Earlier</section><div><div class="start"><span class="ad">Ad</span>One<br>Two</div></div><div>Three</div><section>Stop</section>`
	const selections = `{"bio":{"type":"html_value","schema":{"selector":".start","type":"spaced_text","exclude":".ad","stop_before":"section"}},"name":{"type":"html_value","schema":{"selector":"script","type":"json_assignment","assignment":"window.data","search_all":true,"pointer":"/name","value_type":"string"}}}`
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, source)
	}))
	defer donor.Close()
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
				response = postOperation(t, handler, fmt.Sprintf(`{"mode":%q,"request":{"url":%q},"results":%s}`, mode, donor.URL, selections))
			}
			var result struct{ Results map[string]string }
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != 200 || len(result.Results) != 2 || result.Results["bio"] != "One Two Three" || result.Results["name"] != "Pear" || bytes.Contains(response.Body.Bytes(), []byte(`"body"`)) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
		})
	}
}

func TestHTMLFieldPatternsOfflineAndFetch(t *testing.T) {
	const source = `<p>A<b>B</b><br>C<i>bad</i></p><a href="/item/17">link</a>`
	const selections = `{"lines":{"type":"html_value","schema":{"selector":"p","br_newline":true,"exclude":"i","pattern":"(?m)^C$"}},"id":{"type":"html_value","schema":{"selector":"a","type":"attr","attribute":"href","pattern":"^/item/([0-9]+)$","group":1}}}`
	encoded, _ := json.Marshal(source)
	offline := extractRequest(t, &FetchHandler{}, `{"html":`+string(encoded)+`,"results":`+selections+`}`)
	if offline.Code != 200 || strings.TrimSpace(offline.Body.String()) != `{"results":{"id":"17","lines":"C"}}` {
		t.Fatalf("%d %s", offline.Code, offline.Body)
	}
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, source) }))
	defer donor.Close()
	response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"request":{"url":%q},"results":%s}`, donor.URL, selections))
	result := decodeResult(t, response)
	if string(result.Results["id"]) != `"17"` || string(result.Results["lines"]) != `"C"` {
		t.Fatalf("%s", response.Body)
	}
}

func TestExplicitJSONCarriersOfflineAndFetch(t *testing.T) {
	for _, tc := range []struct{ name, html, schema, want string }{
		{"roundtrip", `<script>context.locationData = JSON.parse(JSON.stringify({"id":1,"breadcrumbs":[{"name":"A"}]}));</script>`, `{"selector":"script","type":"json_assignment","assignment":"context.locationData","wrapper":"json_parse_stringify","pointer":"/breadcrumbs","value_type":"array","items_type":"object"}`, `[{"name":"A"}]`},
		{"let", `<script>let photos = [{"pfile":"a"}]; run();</script>`, `{"selector":"script","type":"json_assignment","assignment":"photos","declaration":"let","value_type":"array"}`, `[{"pfile":"a"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			results := `{"state":{"type":"html_value","schema":` + tc.schema + `}}`
			encoded, _ := json.Marshal(tc.html)
			response := extractRequest(t, &FetchHandler{}, `{"html":`+string(encoded)+`,"results":`+results+`}`)
			if response.Code != 200 || strings.TrimSpace(response.Body.String()) != `{"results":{"state":`+tc.want+`}}` {
				t.Fatalf("offline %d %s", response.Code, response.Body)
			}
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, tc.html) }))
			defer fixture.Close()
			response = postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"request":{"url":%q},"results":%s}`, fixture.URL, results))
			result := decodeResult(t, response)
			if string(result.Results["state"]) != tc.want {
				t.Fatalf("fetch %s", response.Body)
			}
		})
	}
}
