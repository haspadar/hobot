package hobot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/haspadar/hobot/internal/discoveryui"
	"golang.org/x/term"
)

// discoveryTree converts private diagnostic events into safe presentation data.
// A mutex serializes diagnostic and phase events; publication copies owned slices.
type discoveryTree struct {
	mu             sync.Mutex
	history        []string
	view           *discoveryui.View
	model          discoveryui.Model
	started        time.Time
	attemptStarted time.Time
	routes         discoveryRoutes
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
		t.debug(t.model.Activity, safeLabel(e.phase))
		if len(t.model.Attempts) > 0 {
			i := len(t.model.Attempts) - 1
			b := t.model.Attempts[i]
			if len(b.Details) > 0 && strings.HasPrefix(b.Details[len(b.Details)-1], "Phase: ") {
				b.Details = b.Details[:len(b.Details)-1]
			}
			b.Details = append(append([]string(nil), b.Details...), "Phase: "+safeLabel(e.phase))
			t.model.Attempts[i] = b
		}
	case discoveryProbesStarted:
		t.debug("Check proxies", fmt.Sprintf("%d configured", e.total))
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
		var details, selected []string
		selectedProxies := 0
		for _, route := range e.routes {
			if route == "" {
				selected = append(selected, "direct")
			} else {
				selected = append(selected, t.routes.proxy("proxy:"+route))
				selectedProxies++
			}
		}
		t.model.Proxies.Preview = nil
		if len(selected) > 0 {
			t.model.Proxies.Preview = []string{"Selected: " + strings.Join(selected, ", ")}
		}
		if e.total == 0 || e.routes != nil || e.down != nil {
			t.model.Proxies.Label += fmt.Sprintf(" · %d selected", selectedProxies)
			if len(selected) == 0 {
				t.model.Proxies.Preview = []string{"Selected: (none)"}
			}
		}
		for _, route := range e.down {
			details = append(details, "Offline: "+t.routes.proxy("proxy:"+route))
		}
		if len(details) == 0 && len(selected) == 0 {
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
		t.debug("Chromium", "Capturing headers")
		t.model.Activity = "Capture headers"
		t.model.Headers.Label = "Headers  capturing"
	case discoveryHeadersFinished:
		if e.headers == nil {
			t.model.Headers.Label = "Headers  unavailable"
			t.model.Headers.Preview = nil
			t.model.Headers.Details = []string{"Header capture did not complete"}
			t.model.Headers.Tone = discoveryui.Bad
			break
		}
		t.model.Headers.Tone = discoveryui.Good
		t.model.Headers.Label = "Headers  captured from Chromium"
		var details []string
		for _, name := range []string{"User-Agent", "Accept", "Accept-Language"} {
			value := e.headers[name]
			if value == "" {
				value = "(not sent)"
			}
			details = append(details, name+": "+safeLabel(value))
		}
		t.model.Headers.Details = nil
		t.model.Headers.Preview = details
	case discoveryTargetChanged:
		for i, item := range e.attempts {
			if i < len(t.model.Attempts) && item.Superseded {

				t.model.Attempts[i].JSON = ""
			}
		}
	case discoveryPlan:
		t.model.Total = e.total
	case discoverySolverResult:
		t.debug("POST /v1 · request.get", fmt.Sprintf("Attempt %d · %s", e.attempt, e.result))
	case discoverySolverAttempt:
		t.debug("POST /v1 · request.get", fmt.Sprintf("Attempt %d/%d · waiting for response", e.attempt, e.total))
		if len(t.model.Attempts) > 0 {
			i := len(t.model.Attempts) - 1
			t.model.Attempts[i].SolverAttempt = e.attempt
			t.model.Attempts[i].SolverTotal = e.total
		}
	case discoveryAttemptStarted:
		t.model.Skip = e.skip
		t.attemptStarted = time.Now()
		t.model.Activity = fmt.Sprintf("%d/%d %s", len(t.model.Attempts)+1, t.model.Total, discoveryMethod(e.item.Method))
		t.debug(t.model.Activity, "Starting")
		t.model.Attempts = append(t.model.Attempts, discoveryui.Block{ID: fmt.Sprint(len(t.model.Attempts) + 1), Method: discoveryMethod(e.item.Method), Route: t.routes.label(e.item), Verdict: "running", Started: t.attemptStarted, Ordinal: len(t.model.Attempts) + 1, Label: t.model.Activity + "  running", Details: t.routes.details(e.item)})
	case discoveryAttemptFinished:
		t.debug(t.model.Activity, compactVerdict(e.item))
		t.model.Skip = nil
		i := len(t.model.Attempts) - 1
		tone := discoveryui.Bad
		switch describeDiscoveryAttempt(e.item).category {
		case discoverySuccess:
			tone = discoveryui.Good
		case discoveryWarning:
			tone = discoveryui.Warning
		}
		_, operation := discoveryCopyData(e.item)
		t.model.Attempts[i] = discoveryui.Block{JSON: operation, Tone: tone, Method: discoveryMethod(e.item.Method), Route: t.routes.label(e.item), Verdict: compactVerdict(e.item), Ordinal: i + 1, Elapsed: time.Since(t.attemptStarted), ID: fmt.Sprint(i + 1), Label: fmt.Sprintf("%d/%d %s  %s  %.1fs", i+1, t.model.Total, e.item.Method, compactVerdict(e.item), time.Since(t.attemptStarted).Seconds()), Details: append(t.routes.details(e.item), safeLabel(discoveryAttemptText(e.item)))}
	}
	t.publish()
}
func (t *discoveryTree) finish(out io.Writer, report discoveryReport, ctx context.Context) error {
	t.model.Completed = true
	t.model.Exit = true
	t.model.Summary = fmt.Sprintf("%d attempts in %.1fs", len(report.Attempts), time.Since(t.started).Seconds())
	if report.StopReason != "" {
		t.model.Summary += " · Stopped: " + discoveryStopDescription(report)
		if pending := t.model.Total - len(report.Attempts); pending > 0 {
			t.model.Summary += fmt.Sprintf(" · %d untested", pending)
		}
	}
	t.publish()
	stop := context.AfterFunc(ctx, t.view.RequestClose)
	defer stop()
	err := t.view.Wait()
	if err != nil {
		return err
	}
	return t.printResults(out, report)
}

// Only the already exported, safe request reaches presentation and clipboard.
func discoveryCopyData(item discoveryAttempt) (string, string) {
	if item.Outcome != "success" || item.SourceStatus != 200 || item.Operation == nil || item.Command == "" {
		return "", ""
	}
	o := *item.Operation
	if !safeDiscoveryCopyOperation(o) {
		return "", ""
	}
	data, err := json.Marshal(o)
	if err != nil {
		return "", ""
	}
	return item.Command, string(data)
}
