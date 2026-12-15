package hobot

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type transportFixture struct {
	Transport string
	Operation Operation
	Check     struct {
		Status   int
		Contains string
	}
}

func diagnosticCases(t *testing.T, raw string, _ proxyRoutes) []transportFixture {
	t.Helper()
	var fixture struct{ Cases []transportFixture }
	if err := json.Unmarshal([]byte(raw), &fixture); err != nil {
		t.Fatal(err)
	}
	for i := range fixture.Cases {
		shippedConfiguration().RequestDefaults.apply(&fixture.Cases[i].Operation)
	}
	return fixture.Cases
}
func diagnosticTestRun(t *testing.T, routes proxyRoutes) diagnosticRun {
	t.Helper()
	pool := newFingerprintPool()
	t.Cleanup(pool.close)
	return diagnosticRun{routes: routes, fingerprints: pool, budget: 30 * time.Second}
}

type fixtureResult struct {
	ClientStatus, CheckStatus, Phase, Route string
	SourceStatus                            int
}
type fixtureReport struct {
	Cases      []fixtureResult
	StopReason string
}

// Exercise transport guards directly; these fixtures are not a CLI plan format.
func runFetchFixtures(ctx context.Context, r diagnosticRun, fixtures []transportFixture) fixtureReport {
	report := fixtureReport{}
	for _, fixture := range fixtures {
		trace := &diagnosticTrace{phase: "setup"}
		attempt, cancel := context.WithTimeout(context.WithValue(ctx, diagnosticKey{}, trace), fixture.Operation.timeout())
		result, err := r.fetch(attempt, diagnosticCase{Transport: fixture.Transport, Operation: fixture.Operation}, trace)
		if trace.browserCleanup != nil {
			trace.browserCleanup()
		}
		item := fixtureResult{ClientStatus: "ok", Phase: trace.phase, SourceStatus: trace.status, Route: "direct"}
		if item.SourceStatus == 0 {
			item.SourceStatus = result.Status
		}
		if fixture.Operation.Proxy != "" {
			item.Route = "proxy:" + fixture.Operation.Proxy
		}
		if err != nil {
			item.ClientStatus = "error"
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(attempt.Err(), context.DeadlineExceeded) {
			item.ClientStatus = "timeout"
		}
		if trace.unsafe {
			item.ClientStatus = "unsafe_method_blocked"
		}
		if trace.childTarget {
			item.ClientStatus = "child_target_blocked"
		}
		if trace.refused || challengeBody(result.Body) {
			item.ClientStatus = "refusal"
			report.StopReason = "refusal"
		}
		if item.ClientStatus == "ok" && result.Status == fixture.Check.Status && strings.Contains(result.Body, fixture.Check.Contains) {
			item.CheckStatus = "pass"
		}
		cancel()
		report.Cases = append(report.Cases, item)
	}
	return report
}
