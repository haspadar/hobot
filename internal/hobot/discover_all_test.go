package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiscoverKeepsBothSolvedPasses(t *testing.T) {
	var order []string
	solver := func(name string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			order = append(order, name)
			_, _ = io.WriteString(w, `{"status":"ok","solution":{"cookies":[{"name":"cf_clearance","value":"private-pass"}],"userAgent":"Solver/1"}}`)
		}))
	}
	first, second := solver("first"), solver("second")
	defer first.Close()
	defer second.Close()
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "catalog") }))
	defer donor.Close()
	pool := newFingerprintPool()
	defer pool.close()
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
	defer browser.Close()
	run := diagnosticRun{capture: testBrowserHeaders, fingerprints: pool, browser: browser, budget: time.Second, solverPass: true, solvers: []diagnosticSolver{{Name: "first", URL: first.URL}, {Name: "second", URL: second.URL}}}
	report := run.discover(t.Context(), donor.URL, parsedContentChecks(t, "--contains=catalog"), requestDefaults{TimeoutMS: 1000})
	if !reflect.DeepEqual(order, []string{"first", "second", "first", "second"}) || len(report.Attempts) != 7 || report.StopReason != "" {
		t.Fatalf("order=%v report=%+v", order, report)
	}
	for i, route := range []string{"solver:first", "solver:second", "solver:first", "solver:second"} {
		item := report.Attempts[i+2]
		if item.Outcome != "success" || item.Route != route || item.Operation == nil || item.Operation.Request.Solver == "" || item.Command == "" {
			t.Fatalf("attempt=%+v", item)
		}
	}
	for _, item := range report.Attempts[4:6] {
		if item.Method != "cloudflare_tls" || item.Operation.TLSFingerprint != "chrome_154" || item.Route != "solver:"+item.Operation.Request.Solver {
			t.Fatalf("solver TLS replay: %+v", item)
		}
	}
	var out bytes.Buffer
	if err := writeDiscoveryReport(&out, report, true); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "curl -sS ") != 6 || strings.Contains(out.String(), "private-pass") {
		t.Fatal(out.String())
	}
	if report.Attempts[6].Method != "browser" {
		t.Fatalf("attempts=%+v", report.Attempts)
	}
}

func TestDiscoverCommandQuotesOperation(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer target.Close()
	operation := Operation{TimeoutMS: 1000, Mode: "plain", Request: &Request{URL: target.URL + "/it's-$(false)", Headers: map[string]string{"User-Agent": "Pear's $(false) `false`"}}}
	report := (diagnosticRun{}).discoverStage(t.Context(), "plain", "plain", operation, nil, diagnosticSolver{})
	if len(report.Attempts) != 1 || report.Attempts[0].Outcome != "success" {
		t.Fatalf("report=%+v", report)
	}
	// Replace curl with a shell function that prints only its payload argument.
	command := exec.CommandContext(t.Context(), "sh", "-c", `curl() { while [ "$#" -gt 0 ]; do if [ "$1" = '-d' ]; then shift; printf '%s' "$1"; return; fi; shift; done; return 1; }; `+report.Attempts[0].Command)
	payload, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeOperation(bytes.NewReader(payload))
	if err != nil || decoded.Requests[0].URL != operation.Request.URL || decoded.Requests[0].Headers["User-Agent"] != operation.Request.Headers["User-Agent"] {
		t.Fatalf("payload=%s error=%v", payload, err)
	}
}

func TestDiscoverCancellationAfterSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 2 {
			cancel()
			<-r.Context().Done()
			return
		}
		_, _ = io.WriteString(w, "pear")
	}))
	defer source.Close()
	pool := newFingerprintPool()
	defer pool.close()
	run := diagnosticRun{fingerprints: pool}
	report := run.discoverRoutes(ctx, source.URL, nil, requestDefaults{TimeoutMS: 1000}, []string{""}, nil)
	if report.StopReason != "cancelled" || len(report.Attempts) != 2 || report.Attempts[0].Outcome != "success" || report.Attempts[0].Command == "" {
		t.Fatalf("report=%+v", report)
	}
}

func TestDiscoverRejectsRemovedPlanFlags(t *testing.T) {
	for _, name := range []string{"plan", "select", "output", "enable-curl"} {
		t.Run(name, func(t *testing.T) {
			if err := diagnoseCommand([]string{"--" + name + "=unused"}, io.Discard, io.Discard); err == nil {
				t.Fatal("removed option accepted")
			}
		})
	}
	var out bytes.Buffer
	_ = diagnoseCommand([]string{"--help"}, io.Discard, &out)
	for _, removed := range []string{"--plan", "-select", "-output", "hobot diagnose"} {
		if strings.Contains(out.String(), removed) {
			t.Fatal(out.String())
		}
	}
	if code := Run([]string{"diagnose", "--help"}); code == 0 {
		t.Fatal("old command accepted")
	}
}

func TestDiscoveryShippedSolvers(t *testing.T) {
	got := shippedConfiguration().Diagnose
	want := []diagnosticSolver{{Name: "flaresolverr", URL: "http://flaresolverr.hobot.invalid"}, {Name: "byparr", URL: "http://byparr.hobot.invalid"}}
	if got.Budget.Duration != 5*time.Minute || !reflect.DeepEqual(got.Solvers, want) {
		t.Fatalf("defaults=%+v", got)
	}
	var out bytes.Buffer
	if err := diagnoseCommand([]string{"--print-config"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var config configuration
	if err := json.Unmarshal(out.Bytes(), &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Diagnose.Solvers) != 2 || strings.Contains(out.String(), "127.0.0.1:8191") {
		t.Fatalf("config=%s", &out)
	}
}

func TestDiscoverBudgetAfterSuccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	calls := 0
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 2 {
			<-r.Context().Done()
			return
		}
		_, _ = io.WriteString(w, "pear")
	}))
	defer source.Close()
	pool := newFingerprintPool()
	defer pool.close()
	report := (diagnosticRun{fingerprints: pool}).discoverRoutes(ctx, source.URL, nil, requestDefaults{TimeoutMS: 1000}, []string{""}, nil)
	if report.StopReason != "budget" || len(report.Attempts) != 2 || report.Attempts[0].Outcome != "success" || report.Attempts[0].Command == "" {
		t.Fatalf("report=%+v", report)
	}
}

func TestDiscoverUnsafeMethodStopsAfterSuccess(t *testing.T) {
	browser := diagnosticWarmBrowser(t)
	var writes atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			writes.Add(1)
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<main>pear</main><script>const req=new XMLHttpRequest();req.open('PUT','/write',false);req.send('pear')</script>`)
	}))
	defer source.Close()
	pool := newFingerprintPool()
	defer pool.close()
	report := (diagnosticRun{fingerprints: pool, browser: browser}).discoverRoutes(t.Context(), source.URL, nil, requestDefaults{TimeoutMS: 5000}, []string{""}, nil)
	if report.StopReason != "unsafe_method_blocked" || len(report.Attempts) != 3 || report.Attempts[0].Outcome != "success" || report.Attempts[2].Outcome != "unsafe_method_blocked" || writes.Load() != 0 {
		t.Fatalf("writes=%d report=%+v", writes.Load(), report)
	}
}

func TestDiscoverRefusalDoesNotHideUnsafeStop(t *testing.T) {
	browser := diagnosticWarmBrowser(t)
	var writes atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			writes.Add(1)
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<main>_cf_chl_opt</main><script>const req=new XMLHttpRequest();req.open('DELETE','/write',false);req.send()</script>`)
	}))
	defer source.Close()
	pool := newFingerprintPool()
	defer pool.close()
	report := (diagnosticRun{fingerprints: pool, browser: browser}).discoverRoutes(t.Context(), source.URL, nil, requestDefaults{TimeoutMS: 5000}, []string{""}, nil)
	if report.StopReason != "unsafe_method_blocked" {
		t.Fatalf("refusal hid the unsafe stop: writes=%d report=%+v", writes.Load(), report)
	}
	if writes.Load() != 0 {
		t.Fatalf("DELETE reached the source: writes=%d", writes.Load())
	}
}
