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

func TestDiscoveryDefaultSkipsLegacyTerminal(t *testing.T) {
	var out bytes.Buffer
	if view := newDiscoveryTerminal("http://127.0.0.1/", discoveryOutput{writer: &out}); view != nil {
		t.Fatal("default output selected legacy terminal")
	}
	if out.Len() != 0 {
		t.Fatal(out.String())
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

func TestDiscoveryVerboseProgressUpdatesAndStops(t *testing.T) {
	out := &progressObserver{rows: make(chan struct{}, 10)}
	view := &discoveryTerminal{out: out, width: 80, verbosity: 1}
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
	run := diagnosticRun{observer: &discoveryTerminal{out: &out, width: 80, verbosity: 1}, capture: func(context.Context, string) (map[string]string, error) { captured = true; return nil, nil }}
	_, reason := run.prepareHeaders(ctx, "http://127.0.0.1/", requestDefaults{})
	if reason != "cancelled" || captured || out.Len() != 0 {
		t.Fatalf("reason=%q captured=%v output=%q", reason, captured, out.String())
	}
}
