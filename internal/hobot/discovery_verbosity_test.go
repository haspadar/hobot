package hobot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDiscoverySummary(t *testing.T) {
	for _, tc := range []struct {
		name   string
		report discoveryReport
		want   string
	}{
		{"success", discoveryReport{proxyCount: 2, Attempts: []discoveryAttempt{{Method: "plain", Outcome: "success", Route: "proxy:west", Command: "private command"}, {Method: "plain", Outcome: "success"}, {Method: "browser", Outcome: "error"}}}, "2 proxies\nMatched content via plain\n"},
		{"no match", discoveryReport{proxyCount: 1, StopReason: "no_match"}, "1 proxy\nStopped: no eligible attempts completed\n"},
		{"budget after match", discoveryReport{Attempts: []discoveryAttempt{{Method: "browser", Outcome: "success"}}, StopReason: "budget"}, "0 proxies\nMatched content via browser\nStopped: total time budget exhausted\n"},
		{"headers", discoveryReport{StopReason: "headers_unavailable"}, "0 proxies\nStopped: no usable Chromium User-Agent (check Chrome and the display)\n"},
		{"cancelled", discoveryReport{proxyCount: 2, StopReason: "cancelled"}, "2 proxies\nStopped: cancelled\n"},
		{"unsafe", discoveryReport{StopReason: "unsafe_method_blocked"}, "0 proxies\nStopped: unsafe network method blocked\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := writeDiscoverySummary(&out, tc.report); err != nil {
				t.Fatal(err)
			}
			if out.String() != tc.want {
				t.Fatalf("got %q, want %q", out.String(), tc.want)
			}
		})
	}
}

func TestDiscoveryVerbosityOfflineCommand(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	setDiagnosticConfig(t, fmt.Sprintf(`{"proxies":{"west":%q,"duplicate":%q},"diagnose":{"proxy_limit":1}}`, dead.URL, dead.URL))
	for _, flags := range [][]string{nil, {"-v"}, {"-vv"}, {"-vv", "-v"}} {
		t.Run(fmt.Sprint(flags), func(t *testing.T) {
			var out bytes.Buffer
			err := diagnoseCommand(append([]string{"--url", "http://127.0.0.1:1/"}, flags...), &out, io.Discard)
			if err == nil {
				t.Fatal("offline proxies must fail")
			}
			text := out.String()
			if strings.ContainsAny(text, "\x1b\r") {
				t.Fatal(text)
			}
			if len(flags) == 0 && text != "1 proxy\nStopped: proxy connection unavailable\n" {
				t.Fatal(text)
			}
			if reflect.DeepEqual(flags, []string{"-v"}) && (!strings.Contains(text, "0/1 proxies reachable") || strings.Contains(text, "duplicate")) {
				t.Fatal(text)
			}
			if len(flags) > 0 && flags[0] == "-vv" && !strings.Contains(text, "Unavailable proxies: duplicate") {
				t.Fatal(text)
			}
			out.Reset()
			err = diagnoseCommand(append(append([]string{"--url", "http://127.0.0.1:1/", "--json"}, flags...), "--flare-solverr="), &out, io.Discard)
			var report discoveryReport
			if err == nil || json.Unmarshal(out.Bytes(), &report) != nil || len(report.Attempts) != 0 || !reflect.DeepEqual(report.UnavailableProxies, []string{"duplicate"}) || report.StopReason != "proxy_unavailable" {
				t.Fatalf("output=%s error=%v", &out, err)
			}
		})
	}
}

func TestDiscoveryVerbosityCommand(t *testing.T) {
	browserExecutable(t)
	setDiagnosticConfig(t, `{"diagnose":{"solvers":[]}}`)
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<main>pear</main>")
	}))
	defer source.Close()
	for _, flags := range [][]string{nil, {"-v"}, {"-vv"}} {
		for _, match := range []bool{true, false} {
			t.Run(fmt.Sprint(flags, match), func(t *testing.T) {
				marker := "pear"
				if !match {
					marker = "plum"
				}
				var out bytes.Buffer
				err := diagnoseCommand(append([]string{"--url", source.URL, "--contains", marker}, flags...), &out, io.Discard)
				if (err == nil) != match {
					t.Fatalf("output=%s error=%v", &out, err)
				}
				text := out.String()
				if strings.ContainsAny(text, "\x1b\r") {
					t.Fatal(text)
				}
				if len(flags) == 0 && match && text != "0 proxies\nMatched content via plain, tls_fingerprint, browser\n" {
					t.Fatal(text)
				}
				if len(flags) > 0 && !strings.Contains(text, "browser") {
					t.Fatal(text)
				}
				if len(flags) > 0 && flags[0] == "-v" && (strings.Contains(text, "curl") || strings.Contains(text, "Mozilla") || !strings.Contains(text, "200")) {
					t.Fatal(text)
				}
				if len(flags) > 0 && flags[0] == "-vv" && match && strings.Count(text, "curl -sS") != 3 {
					t.Fatal(text)
				}
				if !match && !strings.Contains(text, "3 attempts did not match content") {
					t.Fatal(text)
				}
			})
		}
	}
}

func TestDiscoveryVerbosityTerminal(t *testing.T) {
	for _, level := range []int{1, 2} {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			var out bytes.Buffer
			view := &discoveryTerminal{out: &out, verbosity: level, width: 100, started: time.Now()}
			view.step(1, "Check proxies")
			view.probes(1)([]string{"west"}, nil)
			view.headers(map[string]string{"User-Agent": "Fixture/1"}, false)
			item := discoveryAttempt{Method: "plain", Route: "proxy:west", Outcome: "success", SourceStatus: 200, Command: "curl safe"}
			view.attempt(item, &diagnosticTrace{phase: "network"})(item)
			if err := view.finish(discoveryReport{proxyCount: 1, Attempts: []discoveryAttempt{item}}); err != nil {
				t.Fatal(err)
			}
			text := out.String()
			if !strings.Contains(text, "plain") || !strings.Contains(text, "200") {
				t.Fatal(text)
			}
			if level == 1 && (strings.Contains(text, "Fixture/1") || strings.Contains(text, "curl") || strings.Contains(text, "1/3")) {
				t.Fatal(text)
			}
			if level == 2 && (!strings.Contains(text, "Fixture/1") || !strings.Contains(text, "curl safe")) {
				t.Fatal(text)
			}
		})
	}
}

type failedDiscoveryWriter struct{ err error }

func (w failedDiscoveryWriter) Write([]byte) (int, error) { return 0, w.err }

func TestDiscoveryOutputErrors(t *testing.T) {
	want := errors.New("closed output")
	for _, render := range []func(io.Writer) error{
		func(w io.Writer) error { return writeDiscoverySummary(w, discoveryReport{}) },
		func(w io.Writer) error { return writeDiscoveryReport(w, discoveryReport{}, true) },
		func(w io.Writer) error {
			view := &discoveryTerminal{out: w, verbosity: 1}
			view.headers(nil, false)
			return view.finish(discoveryReport{})
		},
	} {
		if err := render(failedDiscoveryWriter{want}); !errors.Is(err, want) {
			t.Fatalf("error=%v", err)
		}
	}
}

func TestDiscoveryOutputSelection(t *testing.T) {
	var out bytes.Buffer
	for _, level := range []int{0, 1, 2} {
		if view := newDiscoveryTerminal("http://127.0.0.1/", discoveryOutput{writer: &out, json: true, verbosity: level}); view != nil {
			t.Fatal("JSON enabled progress")
		}
		view := newDiscoveryTerminal("http://127.0.0.1/", discoveryOutput{writer: &out, verbosity: level})
		if (view != nil) != (level == 1) {
			t.Fatalf("level=%d view=%+v", level, view)
		}
	}
}
