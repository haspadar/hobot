package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetch(t *testing.T) {
	const operation = `{"mode":"plain","request":{"url":"https://example.invalid/"},"body_encoding":"base64"}`
	for _, tc := range []struct {
		name          string
		api           int
		body, failure string
	}{
		{"success", 200, `{"status":200,"body":"b2s="}`, ""},
		{"source refusal", 200, `{"status":403}`, "upstream HTTP 403"},
		{"api failure", 503, `{"status":200}`, "service HTTP 503"},
		{"missing status", 200, `{}`, "invalid Hobot response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil || r.Method != "POST" || r.URL.Path != "/fetch" || r.Header.Get("Content-Type") != "application/json" || string(body) != operation {
					t.Error("unexpected fetch request")
				}
				w.WriteHeader(tc.api)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			var out bytes.Buffer
			err := fetch(t.Context(), server.URL+"/fetch", strings.NewReader(operation), &out)
			if tc.failure != "" {
				if err == nil || err.Error() != tc.failure || out.Len() != 0 {
					t.Fatalf("got %v and %q", err, out.String())
				}
				return
			}
			if err != nil || out.String() != tc.body {
				t.Fatalf("got %v and %q", err, out.String())
			}
		})
	}
}

func TestFetchRejectsReport(t *testing.T) {
	input := strings.NewReader(`{"attempts":[{"outcome":"success"}]}`)
	err := fetch(t.Context(), "", input, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "expected one fetch Operation") {
		t.Fatalf("unexpected result: %v", err)
	}
}
