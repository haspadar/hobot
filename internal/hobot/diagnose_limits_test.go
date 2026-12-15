package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
			report := (diagnosticRun{budget: 5 * time.Second}).execute(t.Context(), cases)
			if len(report.Cases) != count || hits.Load() != int32(count) || diagnosticOutcome(report, false) != nil {
				t.Fatalf("executed=%d requests=%d stop=%s", len(report.Cases), hits.Load(), report.StopReason)
			}
		})
	}
}

func TestDiagnosticPlanRejectsInvalidSize(t *testing.T) {
	for _, count := range []int{0, 257} {
		if _, err := diagnosticFixturePlan("http://unused.invalid/", count).prepare(proxyRoutes{}); err == nil {
			t.Fatalf("принят план из %d случаев", count)
		}
	}
}

func TestDiagnoseLimitsPrecedence(t *testing.T) {
	config := configFile(t, `{"diagnose":{"budget":"2m"}}`)
	for _, tc := range []struct {
		name   string
		args   []string
		budget time.Duration
	}{
		{"defaults", nil, 5 * time.Minute},
		{"config", []string{"--config", config}, 2 * time.Minute},
		{"CLI before config", []string{"--budget", "3m", "--config", config}, 3 * time.Minute},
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
			if strings.Contains(out.String(), "max_attempts") || got.Diagnose.Budget.Duration != tc.budget {
				t.Fatalf("limits=%+v", got.Diagnose)
			}
		})
	}
}

func TestDiagnoseRejectsRemovedAttemptConfiguration(t *testing.T) {
	for _, value := range []int{0, 1, 64, 256, 257} {
		err := diagnoseCommand([]string{"--config", configFile(t, fmt.Sprintf(`{"diagnose":{"max_attempts":%d}}`, value)), "--print-config"}, io.Discard, io.Discard)
		if err == nil || err.Error() != "invalid config fields or types" {
			t.Fatalf("значение=%d ошибка=%v", value, err)
		}
	}
}

func TestDiagnosticCommandExecutesFullPlan(t *testing.T) {
	var hits atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, "catalog")
	}))
	defer donor.Close()
	data, err := json.Marshal(diagnosticFixturePlan(donor.URL, 256))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = diagnoseCommand([]string{"--plan", configFile(t, string(data)), "--json"}, &out, io.Discard)
	var report diagnosticReport
	if decodeErr := json.Unmarshal(out.Bytes(), &report); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if err != nil || report.StopReason != "" || len(report.Cases) != 256 || hits.Load() != 256 {
		t.Fatalf("случаев=%d запросов=%d остановка=%s ошибка=%v", len(report.Cases), hits.Load(), report.StopReason, err)
	}
}

func TestDiagnosticCancelledPlanDoesNotStartCases(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cases, err := diagnosticFixturePlan("http://unused.invalid/", 17).prepare(proxyRoutes{})
	if err != nil {
		t.Fatal(err)
	}
	report := (diagnosticRun{budget: time.Minute}).execute(ctx, cases)
	if len(report.Cases) != 0 || report.StopReason != "cancelled" || diagnosticOutcome(report, false) == nil {
		t.Fatalf("report=%+v", report)
	}
}

func TestDiagnoseRejectsRemovedAttemptFlag(t *testing.T) {
	for _, args := range [][]string{{"--max-attempts", "1"}, {"--max-attempts=1"}} {
		var stderr bytes.Buffer
		err := diagnoseCommand(args, io.Discard, &stderr)
		if err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -max-attempts") {
			t.Fatalf("error=%v stderr=%s", err, &stderr)
		}
	}
}

func TestDiagnoseHelpOmitsAttemptFlag(t *testing.T) {
	var stderr bytes.Buffer
	err := diagnoseCommand([]string{"--help"}, io.Discard, &stderr)
	if !errors.Is(err, flag.ErrHelp) || stderr.Len() == 0 || strings.Contains(stderr.String(), "max-attempts") {
		t.Fatalf("error=%v help=%s", err, &stderr)
	}
}

func TestDiagnosticProxyLimitIsConfigOnly(t *testing.T) {
	for _, name := range []string{"proxy-limit", "proxy_limit"} {
		t.Run(name, func(t *testing.T) {
			err := diagnoseCommand([]string{"--" + name + "=2", "--print-config"}, io.Discard, io.Discard)
			if err == nil || !strings.Contains(err.Error(), "flag provided but not defined: -"+name) {
				t.Fatalf("expected unknown proxy limit flag, got %v", err)
			}
		})
	}
}

func TestDiagnosticHelpExplainsDirectRoute(t *testing.T) {
	var stderr bytes.Buffer
	err := diagnoseCommand([]string{"--help"}, io.Discard, &stderr)
	if !errors.Is(err, flag.ErrHelp) || !strings.Contains(stderr.String(), "diagnose.proxy_limit") || !strings.Contains(stderr.String(), "direct_last=true") {
		t.Fatalf("missing route policy: %v, %s", err, stderr.String())
	}
}
