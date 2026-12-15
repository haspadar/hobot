package hobot

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDiscoveryDefaultProgress(t *testing.T) {
	for _, reason := range []string{"", "no_match", "cancelled", "budget", "headers_unavailable"} {
		t.Run(reason, func(t *testing.T) {
			var out bytes.Buffer
			view := &discoveryTerminal{out: &out, width: 80, started: time.Now()}
			view.step(1, "Check proxies")
			view.probes(2)([]string{"secret-route"}, []string{"offline-route"})
			stop := view.live(func() string { return "Chromium  Preparing request headers" })
			stop()
			view.headers(map[string]string{"User-Agent": "secret-header"}, false)
			item := discoveryAttempt{Method: "plain", Route: "secret-route", Outcome: "success", SourceStatus: 200}
			view.attempt(item, &diagnosticTrace{phase: "network"})(item)
			report := discoveryReport{proxyCount: 2, StopReason: reason, Attempts: []discoveryAttempt{item}}
			if err := view.finish(report); err != nil {
				t.Fatal(err)
			}
			var summary bytes.Buffer
			if err := writeDiscoverySummary(&summary, report); err != nil {
				t.Fatal(err)
			}
			text := out.String()
			for _, want := range []string{"Checking 2 proxies", "Preparing request headers", "#01 plain", "0.0s"} {
				if !strings.Contains(text, want) {
					t.Fatalf("missing %q in %q", want, text)
				}
			}
			for _, forbidden := range []string{"secret-route", "offline-route", "secret-header", "1/3", "reachable", "200"} {
				if strings.Contains(text, forbidden) {
					t.Fatalf("unexpected %q in %q", forbidden, text)
				}
			}
			if !strings.HasSuffix(text, "\r\033[2K"+summary.String()) || strings.Contains(strings.TrimSuffix(text, summary.String()), "\n") {
				t.Fatalf("persistent progress: %q", text)
			}
		})
	}
}

func TestDiscoveryProgressWidth(t *testing.T) {
	for _, width := range []int{0, 1, 2, 3, 8, 20, 40, 80} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			row := discoveryProgressRow("  ⠋   1.0s  Attempt 01  tls_fingerprint", width)
			if !utf8.ValidString(row) || utf8.RuneCountInString(row) > max(0, width-1) || strings.ContainsAny(row, "\r\n") {
				t.Fatalf("width=%d row=%q", width, row)
			}
		})
	}
}

type progressObserver struct {
	bytes.Buffer
	rows chan struct{}
}

func (w *progressObserver) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	if bytes.HasPrefix(p, []byte("\r\033[2K")) && len(p) > 5 {
		w.rows <- struct{}{}
	}
	return n, err
}

func TestDiscoveryDefaultProgressUpdatesAndStops(t *testing.T) {
	out := &progressObserver{rows: make(chan struct{}, 10)}
	view := &discoveryTerminal{out: out, width: 80}
	stop := view.live(func() string { return "Checking 2 proxies" })
	<-out.rows
	select {
	case <-out.rows:
	case <-time.After(3 * time.Second):
		stop()
		t.Fatal("no live update")
	}
	stop()
	text := out.String()
	if strings.Count(text, "Checking 2 proxies") < 2 || !strings.HasSuffix(text, "\r\033[2K") {
		t.Fatalf("output=%q", text)
	}
}

func TestDiscoveryCancelledBeforeHeaderCapture(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	captured := false
	var out bytes.Buffer
	run := diagnosticRun{terminal: &discoveryTerminal{out: &out, width: 80}, capture: func(context.Context, string) (map[string]string, error) { captured = true; return nil, nil }}
	_, reason := run.prepareHeaders(ctx, "http://127.0.0.1/", requestDefaults{})
	if reason != "cancelled" || captured || out.Len() != 0 {
		t.Fatalf("reason=%q captured=%v output=%q", reason, captured, out.String())
	}
}

func TestDiscoveryNarrowProgressKeepsMethod(t *testing.T) {
	var out bytes.Buffer
	view := &discoveryTerminal{out: &out, width: 24}
	item := discoveryAttempt{Method: "tls_fingerprint", Route: "secret-route"}
	view.attempt(item, &diagnosticTrace{})(item)
	if !strings.Contains(out.String(), "#01 tls_fingerprint") {
		t.Fatalf("method hidden: %q", out.String())
	}
}

func TestDiscoveryNarrowHeaderProgress(t *testing.T) {
	var out bytes.Buffer
	run := diagnosticRun{terminal: &discoveryTerminal{out: &out, width: 24}, capture: testBrowserHeaders}
	_, reason := run.prepareHeaders(t.Context(), "http://127.0.0.1/", requestDefaults{TimeoutMS: 1000})
	if reason != "" || out.String() != "\r\033[2K0s Capture headers\r\033[2K" {
		t.Fatalf("reason=%q output=%q", reason, out.String())
	}
}
