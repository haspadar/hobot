package hobot

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDiscoveryTerminalStages(t *testing.T) {
	var out bytes.Buffer
	view := &discoveryTerminal{out: &out, started: time.Now(), width: 64, color: true}
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	routes, err := (proxyConfig{Proxies: map[string]string{"west": dead.URL}}).routes()
	if err != nil {
		t.Fatal(err)
	}
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != "Fixture/1" {
			t.Errorf("unexpected UA %q", r.UserAgent())
		}
		_, _ = io.WriteString(w, "pear")
	}))
	defer source.Close()
	run := diagnosticRun{terminal: view, budget: time.Second, routes: routes, capture: testBrowserHeaders, discoveryPolicy: diagnoseConfiguration{ProxyLimit: new(1), DirectLast: true}}
	report := run.discover(t.Context(), source.URL+"/?q=hidden", "pear", requestDefaults{TimeoutMS: 1000})
	if err := view.finish(report); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.Contains(text, "hidden") || len(report.Attempts) != 1 {
		t.Fatal(text)
	}
	for _, part := range []string{"1/3", "0/1 proxies reachable", "west", "One direct attempt only", "2/3", "User-Agent", "Fixture/1", "3/3", "01  plain", "200", "1 attempt in"} {
		_, rest, ok := strings.Cut(text, part)
		if !ok {
			t.Fatalf("missing %q in %q", part, out.String())
		}
		text = rest
	}
}

func TestDiscoveryTerminalMonochrome(t *testing.T) {
	var out bytes.Buffer
	view := &discoveryTerminal{out: &out, width: 48}
	view.headers(map[string]string{"User-Agent": "A\x1b[31m", "Accept": strings.Repeat("x", 130), "Cookie": "secret"}, false)
	text := out.String()
	if text == "" || !utf8.ValidString(text) || strings.ContainsAny(text, "\x1b") || strings.Contains(text, "secret") {
		t.Fatal(text)
	}
}

func TestDiscoveryLiveAttempt(t *testing.T) {
	var out bytes.Buffer
	view := &discoveryTerminal{out: &out, width: 80, color: true}
	item := discoveryAttempt{Method: "plain", Route: "direct", Outcome: "refusal", SourceStatus: 403}
	finish := view.attempt(item, &diagnosticTrace{phase: "network"})
	time.Sleep(250 * time.Millisecond)
	finish(item)
	text := out.String()
	if strings.Count(text, "waiting for response") < 2 || strings.Count(text, "403") != 1 || !strings.Contains(text, "\x1b[33m") {
		t.Fatalf("output=%q", text)
	}
}
