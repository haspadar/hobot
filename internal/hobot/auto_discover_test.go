package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
)

func TestDiscoverySucceeded(t *testing.T) {
	cases := []struct {
		name     string
		result   Result
		err      error
		contains string
		want     bool
	}{
		{"real content", Result{Status: 200, Body: "hello"}, nil, "", true},
		{"401", Result{Status: 401, Body: "x"}, nil, "", false},
		{"403", Result{Status: 403, Body: "x"}, nil, "", false},
		{"404", Result{Status: 404, Body: "x"}, nil, "", false},
		{"429", Result{Status: 429, Body: "x"}, nil, "", false},
		{"500", Result{Status: 500, Body: "x"}, nil, "", false},
		{"302", Result{Status: 302, Body: "x"}, nil, "", false},
		{"cf-mitigated", Result{Status: 200, Body: "x", Headers: http.Header{"Cf-Mitigated": {"challenge"}}}, nil, "", false},
		{"challenge body", Result{Status: 200, Body: "<script>_cf_chl_opt=1</script>"}, nil, "", false},
		{"attention required", Result{Status: 200, Body: "Attention Required | Cloudflare"}, nil, "", false},
		{"empty body", Result{Status: 200, Body: ""}, nil, "", false},
		{"contains match", Result{Status: 200, Body: "hello world"}, nil, "world", true},
		{"contains miss", Result{Status: 200, Body: "hello"}, nil, "world", false},
		{"error", Result{}, errors.New("boom"), "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := discoverySucceeded(tc.result, tc.err, tc.contains); got != tc.want {
				t.Fatalf("discoverySucceeded = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDiscoverFetchMethodStopsAtPlain(t *testing.T) {
	browserExecutable(t)
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "hello donor")
	}))
	defer donor.Close()

	var out bytes.Buffer
	if err := diagnoseCommand([]string{"--url", donor.URL}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Method: plain") {
		t.Fatalf("unexpected output: %s", out.String())
	}
	if strings.Contains(out.String(), "Method: browser") {
		t.Fatalf("browser should not run when plain succeeds: %s", out.String())
	}
}

func TestPortableHeaders(t *testing.T) {
	headers := network.Headers{
		"Host":                "example.com",
		"Connection":          "keep-alive",
		"Accept-Encoding":     "gzip, deflate",
		"Cookie":              "session=abc",
		"Authorization":       "Bearer secret",
		"Proxy-Authorization": "Basic secret",
		"Sec-Fetch-Dest":      "document",
		"sec-ch-ua":           `"Chromium"`,
		"User-Agent":          "Mozilla/5.0 Chrome",
		"Accept":              "text/html",
		"Accept-Language":     "de-DE,de",
		"Referer":             "https://ref.example/",
	}
	want := map[string]string{
		"User-Agent":      "Mozilla/5.0 Chrome",
		"Accept":          "text/html",
		"Accept-Language": "de-DE,de",
	}
	got := portableHeaders(headers)
	if len(got) != len(want) {
		t.Fatalf("portableHeaders = %v, want %v", got, want)
	}
	for name, value := range want {
		if got[name] != value {
			t.Fatalf("portableHeaders[%q] = %q, want %q", name, got[name], value)
		}
	}
}

func TestDiscoverExhaustsMethodsAfterRefusalOrMismatch(t *testing.T) {
	for _, tc := range []struct {
		name, body, header string
		status             int
		outcome            string
	}{
		{"unauthorized", "denied", "", 401, "refusal"},
		{"forbidden", "denied", "", 403, "refusal"},
		{"challenge header", "fixture", "challenge", 200, "refusal"},
		{"challenge marker", "_cf_chl_opt", "", 200, "refusal"},
		{"content mismatch", "fixture", "", 200, "content_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.Header().Set("Cf-Mitigated", tc.header)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer donor.Close()
			browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
			defer browser.Close()
			fingerprints := newFingerprintPool()
			defer fingerprints.close()
			report := (diagnosticRun{capture: testBrowserHeaders, browser: browser, fingerprints: fingerprints, budget: time.Second}).discover(t.Context(), donor.URL, "missing", requestDefaults{TimeoutMS: 1000})
			if report.StopReason != "no_match" || hits.Load() != 2 || len(report.Attempts) != 3 || report.Attempts[0].Outcome != tc.outcome {
				t.Fatalf("отчёт=%+v запросов=%d", report, hits.Load())
			}
		})
	}
}

func TestDiscoverRefusalViaProxyThenDirect(t *testing.T) {
	browserExecutable(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "no")
	}))
	defer proxy.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ready")
	}))
	defer source.Close()
	c := shippedConfiguration()
	c.Proxies = map[string]string{"a": proxy.URL}
	c.Diagnose.ProxyLimit = new(1)
	c.Diagnose.DirectLast = true
	var out bytes.Buffer
	if err := diagnoseURL(source.URL, "ready", "", false, c, &out, true); err != nil {
		t.Fatalf("err=%v out=%s", err, &out)
	}
	var report discoveryReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Attempts) != 2 || report.Attempts[0].Outcome != "refusal" || report.Attempts[0].Route != "proxy:a" || report.Attempts[1].Route != "direct" || report.Method != "plain" {
		t.Fatalf("report=%s", &out)
	}
}

func TestDiscoverRefusalViaFirstProxyThenSecond(t *testing.T) {
	browserExecutable(t)
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "no")
	}))
	defer refusing.Close()
	working := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ready")
	}))
	defer working.Close()
	c := shippedConfiguration()
	c.Proxies = map[string]string{"a": refusing.URL, "b": working.URL}
	c.Diagnose.ProxyLimit = new(2)
	c.Diagnose.DirectLast = false
	var out bytes.Buffer
	// The target is the same loopback server that backs proxy "b"; with
	// direct_last=false there is no direct route, so success proves the ladder
	// advanced past the refusing proxy "a" to proxy "b".
	if err := diagnoseURL(working.URL, "ready", "", false, c, &out, true); err != nil {
		t.Fatalf("err=%v out=%s", err, &out)
	}
	var report discoveryReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Attempts) != 2 || report.Attempts[0].Outcome != "refusal" || report.Attempts[0].Route != "proxy:a" || report.Attempts[1].Route != "proxy:b" || report.Attempts[1].Outcome != "success" || report.Method != "plain" {
		t.Fatalf("report=%s", &out)
	}
}

func TestDiscoverHonorsBudget(t *testing.T) {
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
			_, _ = io.WriteString(w, "late fixture")
		}
	}))
	defer donor.Close()
	var out bytes.Buffer
	setDiagnosticConfig(t, `{"diagnose":{"budget":"50ms"}}`)
	err := diagnoseCommand([]string{"--url", donor.URL, "--json"}, &out, io.Discard)
	var report discoveryReport
	if decodeErr := json.Unmarshal(out.Bytes(), &report); decodeErr != nil || err == nil || report.StopReason != "budget" || len(report.Attempts) > 1 || (len(report.Attempts) == 1 && report.Attempts[0].Outcome != "timeout") {
		t.Fatalf("report=%s error=%v decode=%v", &out, err, decodeErr)
	}
}

func TestDiscoverRedactsPublicURL(t *testing.T) {
	browserExecutable(t)
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") == "find-me" {
			_, _ = io.WriteString(w, "fixture")
		}
	}))
	defer donor.Close()
	for _, format := range [][]string{nil, {"--json"}} {
		var out bytes.Buffer
		if err := diagnoseCommand(append([]string{"--url", donor.URL + "?q=find-me#anchor"}, format...), &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "find-me") || strings.Contains(out.String(), "anchor") || strings.Contains(out.String(), "curl") {
			t.Fatalf("report=%s", &out)
		}
		if len(format) > 0 {
			var report discoveryReport
			if err := json.Unmarshal(out.Bytes(), &report); err != nil || !report.URLRedacted || report.Operation == nil || report.Operation.Request.URL != donor.URL {
				t.Fatalf("report=%s error=%v", &out, err)
			}
		}
	}
}

func TestDiscoverValidatesBeforeFetching(t *testing.T) {
	var hits atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, "fixture")
	}))
	defer donor.Close()
	for _, args := range [][]string{
		{"--url", donor.URL + "?token=hidden"},
		{"--url", donor.URL, "--flare-solverr", "http://example.invalid?token=hidden"},
		{"--url", donor.URL, "--flare-solverr", "http://example.invalid", "--control-fixture"},
		{"--url", "http://example.invalid", "--flare-solverr", donor.URL, "--control-fixture"},
		{"--url", donor.URL, "--select", "plain"},
	} {
		if err := diagnoseCommand(args, io.Discard, io.Discard); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("sent %d requests with invalid options", hits.Load())
	}
}

func TestDiscoverCapturesHeadersWithoutSendingNavigation(t *testing.T) {
	browserExecutable(t)
	var hits atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if strings.Contains(r.UserAgent(), "Chrome/") && !strings.Contains(r.UserAgent(), "Headless") && r.Header.Get("Accept") != "" {
			_, _ = io.WriteString(w, "matching content")
		}
	}))
	defer donor.Close()
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	run := diagnosticRun{fingerprints: fingerprints, budget: 15 * time.Second}
	report := run.discover(context.Background(), donor.URL, "matching content", requestDefaults{TimeoutMS: 10000})
	if report.Method != "plain" || hits.Load() != 1 || report.Operation == nil || report.Operation.Request.Headers["User-Agent"] == "" {
		t.Fatalf("report=%+v hits=%d", report, hits.Load())
	}
}
