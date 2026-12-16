package hobot

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestDiscoveryCopyDataUsesExportedOperation(t *testing.T) {
	o := Operation{Mode: "plain", Request: &Request{URL: "http://127.0.0.1/pear", Headers: map[string]string{"User-Agent": "Pear/1"}}}
	item := discoveryAttempt{Outcome: "success", SourceStatus: 200, Operation: &o, Command: "curl safe"}
	command, data := discoveryCopyData(item)
	if command != item.Command || strings.Contains(data, "\n") {
		t.Fatalf("copy data %q %q", command, data)
	}
	var got Operation
	if err := json.Unmarshal([]byte(data), &got); err != nil || got.Request.URL != o.Request.URL {
		t.Fatalf("operation=%s error=%v", data, err)
	}
}

func TestDiscoveryCopyRejectsUnsafeVariants(t *testing.T) {
	for _, tc := range []struct {
		name, url, header, outcome string
		status                     int
	}{
		{"query", "http://127.0.0.1/pear?q=hidden", "User-Agent", "success", 200},
		{"credential", "http://127.0.0.1/pear", "Authorization", "success", 200},
		{"mismatch", "http://127.0.0.1/pear", "User-Agent", "content_mismatch", 200},
		{"non200", "http://127.0.0.1/pear", "User-Agent", "success", 201},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := Operation{Mode: "plain", Request: &Request{URL: tc.url, Headers: map[string]string{tc.header: "hidden"}}}
			command, data := discoveryCopyData(discoveryAttempt{Outcome: tc.outcome, SourceStatus: tc.status, Operation: &o, Command: "curl safe"})
			if command != "" || data != "" {
				t.Fatal("unsafe variant exported")
			}
		})
	}
}

func TestFetchRejectsRemovedReplayOption(t *testing.T) {
	if err := fetchCommand([]string{"--replay", "0123456789abcdef01234567"}, io.Discard); err == nil {
		t.Fatal("removed option accepted")
	}
}
