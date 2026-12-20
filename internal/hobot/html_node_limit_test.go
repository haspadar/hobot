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

func TestHTMLNodeLimitOfflineAndFetch(t *testing.T) {
	html := `<body>` + strings.Repeat(`<i></i>`, 26000) + `<a href="/pear">Pear</a></body>`
	encoded, _ := json.Marshal(html)
	selections := `{"links":{"type":"html_value","schema":{"selector":"a","all":true,"type":"attr","attribute":"href"}}}`
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, html) }))
	defer fixture.Close()
	for _, limit := range []int{0, 75000, 100001, -1, 10} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			offline := extractRequest(t, &FetchHandler{}, fmt.Sprintf(`{"html":%s,"html_max_nodes":%d,"results":%s}`, encoded, limit, selections))
			fetch := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"request":{"url":%q},"html_max_nodes":%d,"results":%s}`, fixture.URL, limit, selections))
			for _, response := range []*httptest.ResponseRecorder{offline, fetch} {
				if limit == 75000 {
					if response.Code != 200 || !strings.Contains(response.Body.String(), `"links":["/pear"]`) {
						t.Fatalf("%d %s", response.Code, response.Body)
					}
				} else if response.Code < 400 {
					t.Fatalf("accepted limit %d: %s", limit, response.Body)
				}
			}
		})
	}
}
