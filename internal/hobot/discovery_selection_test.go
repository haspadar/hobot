package hobot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/haspadar/hobot/internal/discoveryui"
)

func TestDiscoveryProxyLimitOverrideIsRunLocal(t *testing.T) {
	path := diagnosticConfigPath(t)
	original := []byte(`{"diagnose":{"proxy_limit":2,"direct_last":true}}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"--proxy-limit", "0", "--print-config"}, 0},
		{[]string{"--print-config"}, 2},
		{[]string{"--print-config", "--proxy-limit=256"}, 256},
		{[]string{"--proxy-limit=0", "--proxy-limit=1", "--print-config"}, 1},
	} {
		var out bytes.Buffer
		if err := diagnoseCommand(tc.args, &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		var c configuration
		if err := json.Unmarshal(out.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		if c.Diagnose.ProxyLimit == nil || *c.Diagnose.ProxyLimit != tc.want {
			t.Fatalf("limit=%v want=%d", c.Diagnose.ProxyLimit, tc.want)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, original) {
		t.Fatalf("file changed: %s (%v)", data, err)
	}
}

func TestDiscoverySelectionRejectsUnsafeValuesBeforeRequests(t *testing.T) {
	var hits atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer source.Close()
	setDiagnosticConfig(t, `{}`)
	for _, option := range []string{"transport", "proxy-limit"} {
		for _, value := range []string{"hidden-pear", "-1", "257", "1.5", ""} {
			for _, args := range [][]string{{"--" + option + "=" + value, source.URL}, {source.URL, "--" + option, value}} {
				var out, stderr bytes.Buffer
				err := diagnoseCommand(args, &out, &stderr)
				if err == nil || strings.Contains(fmt.Sprint(err)+out.String()+stderr.String(), "hidden-pear") {
					t.Fatalf("option=%s error=%v output=%s %s", option, err, &out, &stderr)
				}
			}
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("requests=%d", hits.Load())
	}
}

func TestDiscoveryUnlimitedProxySelection(t *testing.T) {
	online := httptest.NewServer(http.NotFoundHandler())
	defer online.Close()
	offline := httptest.NewServer(http.NotFoundHandler())
	offline.Close()
	routes, err := (proxyConfig{Proxies: map[string]string{"z": online.URL, "a": online.URL, "b": strings.Replace(online.URL, "http://", "http://fixture:sample@", 1), "down": offline.URL}}).routes()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		limit  int
		direct bool
		want   []string
	}{
		{0, false, []string{"a", "b"}}, {0, true, []string{"a", "b", ""}}, {1, false, []string{"a"}}, {256, true, []string{"a", "b", ""}},
	} {
		run := diagnosticRun{routes: routes, discoveryPolicy: diagnoseConfiguration{ProxyLimit: &tc.limit, DirectLast: tc.direct}}
		got, down := run.availableRoutes(t.Context())
		if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(down, []string{"down"}) {
			t.Fatalf("limit=%d direct=%v routes=%v down=%v", tc.limit, tc.direct, got, down)
		}
	}
}

func TestHTTPDiscoveryKeepsHeadersWithoutOtherStages(t *testing.T) {
	var hits atomic.Int32
	var agent atomic.Value
	agent.Store("")
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		agent.Store(r.Header.Get("User-Agent"))
		_, _ = io.WriteString(w, "pear")
	}))
	defer source.Close()
	run := diagnosticRun{httpOnly: true, capture: testBrowserHeaders, budget: time.Second, solverPass: true, bothBrowsers: true, solvers: []diagnosticSolver{{Name: "unavailable", URL: "http://127.0.0.1:1"}}}
	report := run.discover(t.Context(), source.URL, parsedContentChecks(t, "--contains=pear"), requestDefaults{TimeoutMS: 1000})
	if len(report.Attempts) != 1 || report.Method != "plain" || report.Attempts[0].Outcome != "success" || hits.Load() != 1 || agent.Load() != "Fixture/1" {
		t.Fatalf("report=%+v hits=%d agent=%q", report, hits.Load(), agent.Load())
	}
}

func TestHTTPDiscoveryRedirectStaysPlain(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "pear")
	}))
	defer source.Close()
	run := diagnosticRun{httpOnly: true, capture: testBrowserHeaders, budget: time.Second}
	report := run.discover(t.Context(), source.URL+"/old", nil, requestDefaults{TimeoutMS: 1000})
	if len(report.Attempts) != 1 || report.Operation == nil || report.Operation.Request.URL != source.URL+"/new" || report.Operation.TLSFingerprint != "" {
		t.Fatalf("report=%+v", report)
	}
}

func TestHTTPDiscoveryCommandSkipsSolverPreparation(t *testing.T) {
	browserExecutable(t)
	setDiagnosticConfig(t, `{}`)
	t.Setenv("DOCKER_HOST", "unix:///fixture.sock")
	// The executable would record any managed-solver preparation, even though
	// discovery must not resolve or start either shipped dependency in HTTP mode.
	directory := t.TempDir()
	marker := filepath.Join(directory, "called")
	docker := filepath.Join(directory, "docker")
	if err := os.WriteFile(docker, []byte("#!/bin/sh\n: > '"+marker+"'\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer source.Close()
	var out bytes.Buffer
	if err := diagnoseCommand([]string{source.URL, "--transport", "http", "--json"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var report discoveryReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Attempts) != 1 || report.Attempts[0].Method != "plain" || report.Attempts[0].Operation == nil || report.Attempts[0].Operation.Request.Headers["User-Agent"] == "" {
		t.Fatalf("report=%s", &out)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("solver preparation invoked: %v", err)
	}
}

func TestDiscoveryPreparationShowsOnlySafeValues(t *testing.T) {
	adapter := &discoveryTree{view: discoveryui.New(func() {}, false)}
	adapter.observe(discoveryProbesFinished{total: 2, routes: []string{"east", "west", ""}})
	adapter.observe(discoveryHeadersFinished{headers: map[string]string{"User-Agent": "Fixture/1", "Accept": "text/html", "Cookie": "hidden-cookie", "Authorization": "hidden-token"}})
	if adapter.model.Proxies.Label != "Proxies  2/2 reachable · 2 selected" {
		t.Fatal(adapter.model.Proxies.Label)
	}
	if !reflect.DeepEqual(adapter.model.Proxies.Preview, []string{"Selected: east, west, direct"}) {
		t.Fatal(adapter.model.Proxies.Preview)
	}
	if !reflect.DeepEqual(adapter.model.Headers.Preview, []string{"User-Agent: Fixture/1", "Accept: text/html", "Accept-Language: (not sent)"}) {
		t.Fatal(adapter.model.Headers.Preview)
	}
}

func TestDiscoveryDirectPreparationHasVisibleSelection(t *testing.T) {
	adapter := &discoveryTree{view: discoveryui.New(func() {}, false)}
	run := diagnosticRun{observer: adapter}
	run.availableRoutes(t.Context())
	if adapter.model.Proxies.Label != "Proxies  0 · direct only · 0 selected" || !reflect.DeepEqual(adapter.model.Proxies.Preview, []string{"Selected: direct"}) {
		t.Fatalf("block=%+v", adapter.model.Proxies)
	}
}

func TestHTTPDiscoveryDoesNotCallConfiguredSolvers(t *testing.T) {
	browserExecutable(t)
	var calls atomic.Int32
	solver := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer solver.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer source.Close()
	setDiagnosticConfig(t, fmt.Sprintf(`{"diagnose":{"solvers":[{"name":"fixture","url":%q}]}}`, solver.URL))
	if err := diagnoseCommand([]string{"--transport=http", source.URL, "--flare-solverr", solver.URL, "--json"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatalf("solver calls=%d", calls.Load())
	}
}

func TestDiscoveryUnlimitedProxySelectionExceedsPositiveLimit(t *testing.T) {
	proxy := httptest.NewServer(http.NotFoundHandler())
	defer proxy.Close()
	configured := make(map[string]string, maxDiagnosticProxies+1)
	for i := range maxDiagnosticProxies + 1 {
		name := fmt.Sprintf("edge-%03d", i)
		configured[name] = strings.Replace(proxy.URL, "http://", "http://"+name+":fixture@", 1)
	}
	routes, err := (proxyConfig{Proxies: configured}).routes()
	if err != nil {
		t.Fatal(err)
	}
	run := diagnosticRun{routes: routes, discoveryPolicy: diagnoseConfiguration{ProxyLimit: new(0)}}
	selected, down := run.availableRoutes(t.Context())
	if len(selected) != len(configured) || len(down) != 0 {
		t.Fatalf("selected=%d unavailable=%v", len(selected), down)
	}
}
