package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDiagnoseRouteSelection(t *testing.T) {
	routes, err := (proxyConfig{Proxies: map[string]string{"z": "http://127.0.0.1:2", "a": "http://127.0.0.1:1", "b": "http://127.0.0.1:1"}}).routes()
	if err != nil {
		t.Fatal(err)
	}
	got := diagnosticCandidates(routes)
	if !reflect.DeepEqual(got, []string{"a", "z"}) {
		t.Fatalf("routes=%v error=%v", got, err)
	}
}

func TestDiagnoseProxyLimitConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		valid        bool
	}{
		{"omitted", `{}`, true},
		{"minimum", `{"diagnose":{"proxy_limit":1}}`, true},
		{"maximum", `{"diagnose":{"proxy_limit":256}}`, true},
		{"zero", `{"diagnose":{"proxy_limit":0}}`, false},
		{"negative", `{"diagnose":{"proxy_limit":-1}}`, false},
		{"overflow", `{"diagnose":{"proxy_limit":257}}`, false},
		{"null", `{"diagnose":{"proxy_limit":null}}`, false},
		{"direct without limit", `{"diagnose":{"direct_last":true}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setDiagnosticConfig(t, tc.config)
			err := diagnoseCommand([]string{"--print-config"}, io.Discard, io.Discard)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t error=%v", tc.valid, err)
			}
		})
	}
}

func TestDiagnoseOmittedProxyLimitOutput(t *testing.T) {
	var out bytes.Buffer
	setDiagnosticConfig(t, `{}`)
	if err := diagnoseCommand([]string{"--print-config"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), `"proxy_limit"`) {
		t.Fatalf("omitted limit appeared: %s", &out)
	}
}

func TestDiagnoseOmittedProxyLimitUsesDirectOnly(t *testing.T) {
	browserExecutable(t)
	var proxyHits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxyHits.Add(1)
		_, _ = io.WriteString(w, "ready")
	}))
	defer proxy.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ready")
	}))
	defer source.Close()
	setDiagnosticConfig(t, fmt.Sprintf(`{"proxies":{"edge":%q}}`, proxy.URL))
	var out bytes.Buffer
	if err := diagnoseCommand([]string{"--url", source.URL, "--json"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var report discoveryReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Attempts) != 7 || report.Attempts[0].Route != "direct" || report.Attempts[0].Outcome != "success" || proxyHits.Load() != 0 {
		t.Fatalf("report=%s proxy hits=%d", &out, proxyHits.Load())
	}
}

func TestDiagnoseProxyDiscovery(t *testing.T) {
	browserExecutable(t)
	for _, tc := range []struct {
		name, body string
		status     int
		stop       string
		outcome    string
	}{
		{"success", "ready", 200, "", "success"},
		{"mismatch", "other", 200, "", "content_mismatch"},
		{"forbidden", "no", 403, "", "refusal"},
		{"unauthorized", "no", 401, "", "refusal"},
		{"challenge", "just a moment", 200, "", "refusal"},
		{"server error", "failed", 503, "", "source_status"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var direct atomic.Int32
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { direct.Add(1); _, _ = io.WriteString(w, "ready") }))
			defer source.Close()
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer proxy.Close()
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			dead := "http://" + listener.Addr().String()
			_ = listener.Close()
			c := shippedConfiguration()
			c.Proxies = map[string]string{"a": dead, "b": strings.Replace(proxy.URL, "http://", "http://user:secret@", 1)}
			c.Diagnose.ProxyLimit = new(1)
			c.Diagnose.DirectLast = true
			var out bytes.Buffer
			err = diagnoseURL(source.URL, parsedContentChecks(t, "--contains=ready"), nil, false, false, c, discoveryOutput{writer: &out, json: true})
			var report discoveryReport
			if decodeErr := json.Unmarshal(out.Bytes(), &report); decodeErr != nil {
				t.Fatal(decodeErr)
			}
			wantAttempts := 5
			if err != nil || len(report.Attempts) != wantAttempts || !reflect.DeepEqual(report.UnavailableProxies, []string{"a"}) || report.Attempts[0].Route != "proxy:b" || report.Attempts[0].Outcome != tc.outcome || report.StopReason != tc.stop || direct.Load() < 3 || strings.Contains(out.String(), "secret") {
				t.Fatalf("report=%s error=%v direct=%d", out.String(), err, direct.Load())
			}
			wantProxy := ""
			if tc.name == "success" {
				wantProxy = "b"
			}
			if report.Operation == nil || report.Operation.Proxy != wantProxy {
				t.Fatalf("report=%s error=%v", out.String(), err)
			}
		})
	}
}

func TestDiagnoseDirectLast(t *testing.T) {
	browserExecutable(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	dead := proxy.URL
	proxy.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ready") }))
	defer source.Close()
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprint(direct), func(t *testing.T) {
			c := shippedConfiguration()
			c.Proxies = map[string]string{"a": dead}
			c.Diagnose.ProxyLimit = new(1)
			c.Diagnose.DirectLast = direct
			var out bytes.Buffer
			err := diagnoseURL(source.URL, parsedContentChecks(t, "--contains=ready"), nil, false, false, c, discoveryOutput{writer: &out, json: true})
			var report discoveryReport
			if e := json.Unmarshal(out.Bytes(), &report); e != nil {
				t.Fatal(e)
			}
			if direct {
				if err != nil || len(report.Attempts) != 3 || report.Attempts[0].Route != "direct" {
					t.Fatalf("%s %v", out.String(), err)
				}
			} else if err == nil || len(report.Attempts) != 0 || report.StopReason != "proxy_unavailable" {
				t.Fatalf("%s %v", out.String(), err)
			}
		})
	}
}

func TestDiagnoseUnsupportedProxyNeverDirect(t *testing.T) {
	var hits atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer source.Close()
	routes, _ := (proxyConfig{Proxies: map[string]string{"auth": "http://user:secret@127.0.0.1:1"}}).routes()
	for _, tc := range []struct{ transport, proxy string }{{"plain", "missing"}, {"browser", "auth"}} {
		r := diagnosticRun{routes: routes}
		_, err := r.fetch(context.Background(), diagnosticCase{Transport: tc.transport, Operation: Operation{Mode: "plain", Proxy: tc.proxy, Request: &Request{URL: source.URL}}}, &diagnosticTrace{})
		if err == nil || hits.Load() != 0 {
			t.Fatalf("%+v error=%v hits=%d", tc, err, hits.Load())
		}
	}
}

func diagnosticConfigPath(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	configDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	userPath := filepath.Join(configDir, "hobot", "diagnose.json")
	if err = os.MkdirAll(filepath.Dir(userPath), 0700); err != nil {
		t.Fatal(err)
	}
	return userPath
}
func setDiagnosticConfig(t *testing.T, data string) {
	t.Helper()
	// Contract fixtures do not launch dependency containers. Real managed
	// dependencies are exercised by the explicit Docker integration test.
	t.Setenv("DOCKER_HOST", "tcp://managed-fixture.invalid:2376")
	t.Setenv("DOCKER_CONTEXT", "")
	if err := os.WriteFile(diagnosticConfigPath(t), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestDiagnoseUserConfiguration(t *testing.T) {
	userPath := diagnosticConfigPath(t)
	proxyPath := filepath.Join(t.TempDir(), "proxies.json")
	write := func(path, data string) {
		t.Helper()
		if e := os.WriteFile(path, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(userPath, fmt.Sprintf(`{"diagnose":{"proxy_config":%q,"proxy_limit":5,"direct_last":true}}`, proxyPath))
	for _, alias := range []string{"first", "updated"} {
		write(proxyPath, fmt.Sprintf(`{"proxies":{%q:"http://127.0.0.1:1"}}`, alias))
		var out bytes.Buffer
		if e := diagnoseCommand([]string{"--print-config"}, &out, io.Discard); e != nil {
			t.Fatal(e)
		}
		if !strings.Contains(out.String(), alias) {
			t.Fatalf("%s", out.String())
		}
	}
	write(userPath, `invalid`)
	if e := diagnoseCommand([]string{"--print-config"}, io.Discard, io.Discard); e == nil {
		t.Fatal("invalid user config accepted")
	}
	for _, data := range []string{`{"diagnose":{"proxy_config":"relative"}}`, fmt.Sprintf(`{"diagnose":{"proxy_config":%q},"proxies":{"a":"http://127.0.0.1:1"}}`, proxyPath)} {
		write(userPath, data)
		if e := diagnoseCommand([]string{"--print-config"}, io.Discard, io.Discard); e == nil {
			t.Fatal("invalid proxy reference accepted")
		}
	}
}

func TestDiagnoseMidRequestDisconnectContinuesNextRoute(t *testing.T) {
	browserExecutable(t)
	var next atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Error("hijacking unavailable")
			return
		}
		conn, _, err := hijacker.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	defer proxy.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { next.Add(1); _, _ = io.WriteString(w, "ready") }))
	defer other.Close()
	c := shippedConfiguration()
	c.Proxies = map[string]string{"a": strings.Replace(proxy.URL, "http://", "http://user:secret@", 1), "b": other.URL}
	c.Diagnose.ProxyLimit = new(2)
	c.Diagnose.DirectLast = true
	var out bytes.Buffer
	err := diagnoseURL(other.URL, parsedContentChecks(t, "--contains=ready"), nil, false, false, c, discoveryOutput{writer: &out, json: true})
	var report discoveryReport
	if e := json.Unmarshal(out.Bytes(), &report); e != nil {
		t.Fatal(e)
	}
	// A mid-request disconnect is a local error, not a proxy dial failure: it is
	// recorded, and discovery still advances to the next route within the ladder.
	if err != nil || next.Load() < 3 || len(report.Attempts) != 8 || report.Attempts[0].Outcome != "error" || report.Attempts[0].Route != "proxy:a" || report.Attempts[1].Route != "proxy:b" || report.Method != "plain" || strings.Contains(out.String(), "secret") {
		t.Fatalf("report=%s error=%v next=%d", out.String(), err, next.Load())
	}
}

func TestDiagnoseDiscoveryContinuesPastFormerDefault(t *testing.T) {
	browserExecutable(t)
	var hits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		body := "other"
		if hits.Add(1) == 65 {
			body = "ready"
		}
		_, _ = io.WriteString(w, body)
	}))
	defer proxy.Close()
	c := shippedConfiguration()
	c.Diagnose.ProxyLimit = new(65)
	c.Proxies = make(map[string]string)
	for i := range 65 {
		name := fmt.Sprintf("route-%02d", i)
		c.Proxies[name] = strings.Replace(proxy.URL, "http://", "http://"+name+":secret@", 1)
	}
	var out bytes.Buffer
	err := diagnoseURL("http://source.invalid/", parsedContentChecks(t, "--contains=ready"), nil, false, false, c, discoveryOutput{writer: &out, json: true})
	var report discoveryReport
	if decodeErr := json.Unmarshal(out.Bytes(), &report); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if err != nil || len(report.Attempts) != 130 || hits.Load() != 130 || report.Method != "plain" || report.StopReason != "" || report.Operation == nil || report.Operation.Proxy != "route-64" {
		t.Fatalf("отчёт=%s ошибка=%v запросов=%d", &out, err, hits.Load())
	}
}

type discoveryPlanRecorder struct {
	total int
	rows  []string
}

func (p *discoveryPlanRecorder) observe(event discoveryEvent) {
	switch e := event.(type) {
	case discoveryPlan:
		p.total = e.total
	case discoveryAttemptStarted:
		p.rows = append(p.rows, e.item.Method+" "+e.item.Route)
		e.skip()
	}
}

func TestDiscoveryPlansEligibleBrowserAndSolverRows(t *testing.T) {
	routes, err := (proxyConfig{Proxies: map[string]string{
		"edge":    "http://127.0.0.1:1",
		"private": "http://user:pass@127.0.0.1:2",
	}}).routes()
	if err != nil {
		t.Fatal(err)
	}
	plan := &discoveryPlanRecorder{}
	run := diagnosticRun{
		observer: plan, routes: routes, bothBrowsers: true, solverPass: true,
		solvers: []diagnosticSolver{{Name: "one", URL: "http://127.0.0.1:3"}, {Name: "two", URL: "http://127.0.0.1:3"}},
	}
	run.discoverRoutes(t.Context(), "https://example.test/", nil, requestDefaults{TimeoutMS: 1000}, []string{"edge", "private", ""}, nil)
	want := []string{
		"plain proxy:edge", "plain proxy:private", "plain direct",
		"tls_fingerprint proxy:edge", "tls_fingerprint proxy:private", "tls_fingerprint direct",
		"cloudflare proxy:edge solver:one", "cloudflare proxy:private solver:one", "cloudflare solver:one",
		"cloudflare proxy:edge solver:two", "cloudflare proxy:private solver:two", "cloudflare solver:two",
		"cloudflare_tls proxy:edge solver:one", "cloudflare_tls proxy:private solver:one", "cloudflare_tls solver:one",
		"cloudflare_tls proxy:edge solver:two", "cloudflare_tls proxy:private solver:two", "cloudflare_tls solver:two",
		"browser proxy:edge", "browser direct", "browser_headed proxy:edge", "browser_headed direct",
	}
	if plan.total != len(want) || !reflect.DeepEqual(plan.rows, want) {
		t.Fatalf("plan %d: %v", plan.total, plan.rows)
	}
}
