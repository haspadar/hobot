package hobot

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/haspadar/hobot/internal/discoveryui"
	"golang.org/x/term"
)

// discoveryTree converts private diagnostic events into safe presentation data.
// A mutex serializes diagnostic and phase events; publication copies owned slices.
type discoveryTree struct {
	mu             sync.Mutex
	view           *discoveryui.View
	model          discoveryui.Model
	started        time.Time
	attemptStarted time.Time
}

func startDiscoveryTree(out io.Writer, cancel func()) (*discoveryTree, error) {
	f, ok := out.(*os.File)
	if !ok || os.Getenv("TERM") == "dumb" || !term.IsTerminal(int(f.Fd())) || !discoveryForeground(os.Stdin, f) {
		return nil, nil
	}
	t := &discoveryTree{view: discoveryui.New(cancel, os.Getenv("NO_COLOR") == ""), started: time.Now()}
	t.model = discoveryui.Model{Proxies: discoveryui.Block{Label: "Proxies  pending"}, Headers: discoveryui.Block{Label: "Headers  pending"}, Started: t.started}
	t.publish()
	if err := t.view.Start(nil); err != nil {
		return nil, err
	}
	return t, nil
}
func (t *discoveryTree) publish() {
	m := t.model
	m.Attempts = append([]discoveryui.Block(nil), m.Attempts...)
	t.view.Update(m)
}
func (t *discoveryTree) observe(event discoveryEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch e := event.(type) {
	case discoveryPhase:
		if len(t.model.Attempts) > 0 {
			i := len(t.model.Attempts) - 1
			b := t.model.Attempts[i]
			b.Details = []string{b.Details[0], "Phase: " + safeLabel(e.phase)}
			t.model.Attempts[i] = b
		}
	case discoveryProbesStarted:
		t.model.Activity = "Checking proxies"
		t.model.Proxies.Label = fmt.Sprintf("Proxies  checking %d", e.total)
	case discoveryProbesFinished:
		t.model.Proxies.Label = fmt.Sprintf("Proxies  %d/%d reachable", e.total-len(e.down), e.total)
		if e.total == 0 {
			t.model.Proxies.Label = "Proxies  0 · direct only"
		}
		if e.total > 0 && e.routes == nil && e.down == nil {
			t.model.Proxies.Label = "Proxies  interrupted"
		}
		var details []string
		for _, route := range e.routes {
			if route != "" {
				details = append(details, "Selected: "+safeLabel(route))
			}
		}
		for _, route := range e.down {
			details = append(details, "Offline: "+safeLabel(route))
		}
		if len(details) == 0 {
			if e.total == 0 {
				details = append(details, "Direct only")
			} else {
				details = append(details, "No route selected")
			}
		}
		t.model.Proxies.Tone = discoveryui.Good
		if e.total > 0 && len(e.down) == e.total {
			t.model.Proxies.Tone = discoveryui.Bad
		}
		if e.total > 0 && e.routes == nil && e.down == nil {
			details = []string{"Probe interrupted"}
			t.model.Proxies.Tone = discoveryui.Warning
		}
		t.model.Proxies.Details = details
	case discoveryHeadersStarted:
		t.model.Activity = "Capture headers"
		t.model.Headers.Label = "Headers  capturing"
	case discoveryHeadersFinished:
		if e.headers == nil {
			t.model.Headers.Label = "Headers  unavailable"
			t.model.Headers.Details = []string{"Header capture did not complete"}
			t.model.Headers.Tone = discoveryui.Bad
			break
		}
		t.model.Headers.Tone = discoveryui.Good
		t.model.Headers.Label = "Headers  captured from Chromium"
		var details []string
		for _, name := range []string{"User-Agent", "Accept", "Accept-Language"} {
			if value := e.headers[name]; value != "" {
				details = append(details, name+": "+safeLabel(value))
			}
		}
		t.model.Headers.Details = details
	case discoveryPlan:
		t.model.Total = e.total
	case discoveryAttemptStarted:
		t.attemptStarted = time.Now()
		t.model.Activity = fmt.Sprintf("%d/%d %s", len(t.model.Attempts)+1, t.model.Total, e.item.Method)
		t.model.Attempts = append(t.model.Attempts, discoveryui.Block{ID: fmt.Sprint(len(t.model.Attempts) + 1), Method: e.item.Method, Verdict: "running", Started: t.attemptStarted, Ordinal: len(t.model.Attempts) + 1, Label: t.model.Activity + "  running", Details: []string{safeLabel(e.item.Route), "Waiting for response"}})
	case discoveryAttemptFinished:
		i := len(t.model.Attempts) - 1
		tone := discoveryui.Bad
		switch describeDiscoveryAttempt(e.item).category {
		case discoverySuccess:
			tone = discoveryui.Good
		case discoveryWarning:
			tone = discoveryui.Warning
		}
		t.model.Attempts[i] = discoveryui.Block{Tone: tone, Method: e.item.Method, Verdict: compactVerdict(e.item), Ordinal: i + 1, Elapsed: time.Since(t.attemptStarted), ID: fmt.Sprint(i + 1), Label: fmt.Sprintf("%d/%d %s  %s  %.1fs", i+1, t.model.Total, e.item.Method, compactVerdict(e.item), time.Since(t.attemptStarted).Seconds()), Details: []string{safeLabel(e.item.Route), safeLabel(discoveryAttemptText(e.item))}}
	}
	t.publish()
}
func (t *discoveryTree) finish(out io.Writer, report discoveryReport, autoExit bool, ctx context.Context) error {
	replay := prepareDiscoveryReplay(report)
	t.model.Completed = true
	t.model.Exit = autoExit || ctx.Err() != nil
	t.model.Summary = fmt.Sprintf("%d attempts in %.1fs", len(report.Attempts), time.Since(t.started).Seconds())
	if report.StopReason != "" {
		t.model.Summary += " · Stopped: " + discoveryStopDescription(report)
	}
	t.model.Commands = replay
	t.publish()
	stop := context.AfterFunc(ctx, t.view.RequestClose)
	defer stop()
	err := t.view.Wait()
	// The screen is restored before the permanent report is written.
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintln(out, t.model.Proxies.Label+"\n"+t.model.Headers.Label); err != nil {
		return err
	}
	for _, block := range t.model.Attempts {
		if _, err = fmt.Fprintf(out, "%3d/%-3d %-15s %-23s %6.1fs\n", block.Ordinal, t.model.Total, block.Method, block.Verdict, block.Elapsed.Seconds()); err != nil {
			return err
		}
	}
	if _, err = fmt.Fprintln(out, t.model.Summary); err != nil {
		return err
	}
	if err = writeDiscoverySummary(out, report); err != nil {
		return err
	}
	for _, line := range replay {
		if _, err = fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	return nil
}

// prepareDiscoveryReplay is called once per interactive report. Its safe output
// is reused by both the completed tree and permanent scrollback.
func prepareDiscoveryReplay(report discoveryReport) []string {
	store := &discoveryReplayStore{}
	defer store.close()
	warnings := make(map[string]bool)
	var lines []string
	for _, item := range report.Attempts {
		if item.Outcome != "success" || item.SourceStatus != 200 || item.Operation == nil || item.Command == "" {
			continue
		}
		id, err := store.saveMode(*item.Operation, item.replaySolver, item.replayHeaded)
		if err != nil {
			if !warnings[err.Error()] {
				lines = append(lines, "Replay unavailable: "+err.Error())
				warnings[err.Error()] = true
			}
			continue
		}
		lines = append(lines, safeLabel(item.Method+" | "+item.Route), "hobot fetch --replay "+id)
	}
	return lines
}
