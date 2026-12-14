package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func diagnosticFixturePlan(target string, count int) diagnosticPlan {
	plan := diagnosticPlan{}
	for i := range count {
		plan.Cases = append(plan.Cases, diagnosticCase{
			Name: fmt.Sprintf("case-%d", i), Transport: "plain",
			Operation: Operation{Request: &Request{URL: target}},
			Check:     diagnosticCheck{Status: 200, Contains: "catalog"},
		})
	}
	return plan
}

func TestDiagnosticPlanAcceptsLargerExplicitPlans(t *testing.T) {
	for _, count := range []int{17, 64, 256} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			var hits atomic.Int32
			donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				_, _ = io.WriteString(w, "catalog")
			}))
			defer donor.Close()
			cases, err := diagnosticFixturePlan(donor.URL, count).prepare(proxyRoutes{})
			if err != nil {
				t.Fatal(err)
			}
			report := (diagnosticRun{budget: 5 * time.Second, attempts: count}).execute(t.Context(), cases)
			if len(report.Cases) != count || hits.Load() != int32(count) || diagnosticOutcome(report, false) != nil {
				t.Fatalf("executed=%d requests=%d stop=%s", len(report.Cases), hits.Load(), report.StopReason)
			}
		})
	}
}

func TestDiagnosticPlanRejectsAboveUpperBound(t *testing.T) {
	if _, err := diagnosticFixturePlan("http://unused.invalid/", 257).prepare(proxyRoutes{}); err == nil {
		t.Fatal("accepted 257 cases")
	}
}

func TestDiagnoseLimitsPrecedence(t *testing.T) {
	config := configFile(t, `{"diagnose":{"budget":"2m","max_attempts":17}}`)
	for _, tc := range []struct {
		name     string
		args     []string
		attempts int
		budget   time.Duration
	}{
		{"defaults", nil, 64, 5 * time.Minute},
		{"config", []string{"--config", config}, 17, 2 * time.Minute},
		{"CLI before config", []string{"--max-attempts", "256", "--budget", "3m", "--config", config}, 256, 3 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := diagnoseCommand(append(tc.args, "--print-config"), &out, io.Discard); err != nil {
				t.Fatal(err)
			}
			var got configuration
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Diagnose.MaxAttempts != tc.attempts || got.Diagnose.Budget.Duration != tc.budget {
				t.Fatalf("limits=%+v", got.Diagnose)
			}
		})
	}
}

func TestDiagnoseRejectsInvalidAttemptBounds(t *testing.T) {
	for _, value := range []int{0, 257} {
		for _, args := range [][]string{
			{"--max-attempts", fmt.Sprint(value), "--print-config"},
			{"--config", configFile(t, fmt.Sprintf(`{"diagnose":{"max_attempts":%d}}`, value)), "--print-config"},
		} {
			if err := diagnoseCommand(args, io.Discard, io.Discard); err == nil {
				t.Fatalf("accepted %v", args)
			}
		}
	}
}

func TestDiagnosticLowerLimitRetainsStopAndFailure(t *testing.T) {
	var hits atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, "catalog")
	}))
	defer donor.Close()
	data, err := json.Marshal(diagnosticFixturePlan(donor.URL, 65))
	if err != nil {
		t.Fatal(err)
	}
	path := configFile(t, string(data))
	var out bytes.Buffer
	err = diagnoseCommand([]string{"--plan", path, "--json"}, &out, io.Discard)
	var report diagnosticReport
	if decodeErr := json.Unmarshal(out.Bytes(), &report); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if err == nil || report.StopReason != "attempt_limit" || len(report.Cases) != 64 || hits.Load() != 64 {
		t.Fatalf("cases=%d requests=%d stop=%s error=%v", len(report.Cases), hits.Load(), report.StopReason, err)
	}
}

func TestDiagnosticCancelledPlanDoesNotStartCases(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cases, err := diagnosticFixturePlan("http://unused.invalid/", 17).prepare(proxyRoutes{})
	if err != nil {
		t.Fatal(err)
	}
	report := (diagnosticRun{budget: time.Minute, attempts: 256}).execute(ctx, cases)
	if len(report.Cases) != 0 || report.StopReason != "cancelled" || diagnosticOutcome(report, false) == nil {
		t.Fatalf("report=%+v", report)
	}
}
