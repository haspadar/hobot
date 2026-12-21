package hobot

// discoveryObserver is the diagnostic progress boundary. It carries domain
// events only: diagnostic execution never knows which presentation consumes them.
type discoveryObserver interface{ observe(discoveryEvent) }
type discoveryEvent interface{ isDiscoveryEvent() }
type discoveryEventTag struct{}

func (discoveryEventTag) isDiscoveryEvent() {}

type discoveryProbesStarted struct {
	discoveryEventTag
	total int
}
type discoveryProbesFinished struct {
	discoveryEventTag
	total        int
	routes, down []string
}
type discoveryHeadersStarted struct{ discoveryEventTag }
type discoveryHeadersFinished struct {
	discoveryEventTag
	headers map[string]string
	virtual bool
}
type discoveryPhase struct {
	discoveryEventTag
	phase string
}

type discoveryTargetChanged struct {
	discoveryEventTag
	attempts []discoveryAttempt
}

type discoveryPlan struct {
	discoveryEventTag
	total int
}
type discoverySolverResult struct {
	discoveryEventTag
	attempt int
	result  string
}
type discoverySolverAttempt struct {
	discoveryEventTag
	attempt, total int
}

type discoveryAttemptStarted struct {
	skip func()
	discoveryEventTag
	item  discoveryAttempt
	trace *diagnosticTrace
}
type discoveryAttemptFinished struct {
	discoveryEventTag
	item discoveryAttempt
}

func (r diagnosticRun) observe(event discoveryEvent) {
	if r.observer != nil {
		r.observer.observe(event)
	}
}

// Verbose terminal rendering is an adapter of the same event stream.
func (t *discoveryTerminal) observe(event discoveryEvent) {
	switch e := event.(type) {
	case discoveryProbesStarted:
		t.step(1, "Check proxies")
		t.pending = t.probes(e.total)
	case discoveryProbesFinished:
		if t.pending != nil {
			t.pending(e.routes, e.down)
			t.pending = nil
		}
	case discoveryHeadersStarted:
		t.step(2, "Capture browser headers")
		t.stop = t.live(func() string {
			return "Chromium  Preparing request headers"
		})
	case discoveryHeadersFinished:
		if t.stop != nil {
			t.stop()
			t.stop = nil
		}
		if e.headers != nil {
			t.headers(e.headers, e.virtual)
		}
	case discoveryAttemptStarted:
		t.attemptDone = t.attempt(e.item, e.trace)
	case discoveryAttemptFinished:
		if t.attemptDone != nil {
			t.attemptDone(e.item)
			t.attemptDone = nil
		}
	}
}
