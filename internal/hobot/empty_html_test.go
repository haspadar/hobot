package hobot

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const emptyListingResults = `{"listing":{"type":"html_value","schema":{"type":"object","fields":{"urls":{"selector":"a","all":true,"type":"attr","attribute":"href"},"total":{"selector":"[data-total]","type":"attr","attribute":"data-total"}}}}}`

func TestEmptyHTMLListing(t *testing.T) {
	for _, mode := range []string{"plain", "offline"} {
		t.Run(mode, func(t *testing.T) {
			var response *httptest.ResponseRecorder
			if mode == "offline" {
				response = extractRequest(t, &FetchHandler{}, `{"html":"","results":`+emptyListingResults+`}`)
			} else {
				donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "text/html; charset=UTF-8")
					w.WriteHeader(http.StatusOK)
				}))
				defer donor.Close()
				response = postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"request":{"url":%q},"results":%s}`, donor.URL, emptyListingResults))
			}
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"listing":{"total":null,"urls":[]}`) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
		})
	}
}

func TestEmptyHTMLFailureBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		encoding string
		length   string
		results  string
		api      int
	}{
		{"required", 200, "", "", strings.Replace(emptyListingResults, `"selector":"a"`, `"selector":"a","required":true`, 1), 502},
		{"read failure", 200, "", "10", emptyListingResults, 502},
		{"invalid gzip", 200, "gzip", "", emptyListingResults, 502},
		{"empty XML", 200, "", "", `{"locations":{"type":"xml_value","xml_schema":{"path":["urlset","url","loc"]}}}`, 502},
		{"no content", 204, "", "", emptyListingResults, 200},
		{"upstream failure", 503, "", "", emptyListingResults, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html; charset=UTF-8")
				if tc.encoding != "" {
					w.Header().Set("Content-Encoding", tc.encoding)
				}
				if tc.length != "" {
					w.Header().Set("Content-Length", tc.length)
				}
				w.WriteHeader(tc.status)
			}))
			defer donor.Close()
			response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"retry":false,"request":{"url":%q,"headers":{"Accept-Encoding":"gzip"}},"results":%s}`, donor.URL, tc.results))
			if response.Code != tc.api || strings.Contains(response.Body.String(), `"results"`) {
				t.Fatalf("HTTP=%d %s", response.Code, response.Body)
			}
			if tc.api == 200 && decodeResult(t, response).Status != tc.status {
				t.Fatalf("upstream status changed: %s", response.Body)
			}
		})
	}
	response := extractRequest(t, &FetchHandler{}, `{"html":"","results":`+strings.Replace(emptyListingResults, `"selector":"a"`, `"selector":"a","required":true`, 1)+`}`)
	if response.Code != 422 || strings.Contains(response.Body.String(), `"results"`) {
		t.Fatalf("HTTP=%d %s", response.Code, response.Body)
	}
}
