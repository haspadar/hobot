package hobot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFlareSolverrForwardsProxyToSolver(t *testing.T) {
	type capture struct {
		raw     []byte
		request solverRequest
		headers http.Header
	}
	for _, tc := range []struct {
		name      string
		proxy     string
		wantURL   string
		wantCreds bool
		wantUser  string
		wantPass  string
	}{
		{name: "empty password", proxy: "http://pear:@proxy.example:8080", wantURL: "http://proxy.example:8080", wantCreds: true, wantUser: "pear"},
		{name: "default HTTP port", proxy: "http://pear:secret@proxy.example", wantURL: "http://proxy.example:80", wantCreds: true, wantUser: "pear", wantPass: "secret"},
		{name: "default HTTPS port", proxy: "https://pear:secret@proxy.example", wantURL: "https://proxy.example:443", wantCreds: true, wantUser: "pear", wantPass: "secret"},
		{name: "default SOCKS5 port", proxy: "socks5h://pear:secret@proxy.example", wantURL: "socks5://proxy.example:1080", wantCreds: true, wantUser: "pear", wantPass: "secret"},
		{name: "no credentials", proxy: "http://proxy.example:8080", wantURL: "http://proxy.example:8080"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured := make(chan capture, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read request: %v", err)
				}
				var request solverRequest
				if err := json.Unmarshal(raw, &request); err != nil {
					t.Errorf("decode request: %v", err)
				}
				captured <- capture{raw: raw, request: request, headers: r.Header.Clone()}
				_, _ = io.WriteString(w, `{"status":"ok","solution":{"userAgent":"ua","cookies":[{"name":"cf_clearance","value":"pass"}]}}`)
			}))
			defer server.Close()
			proxy, err := url.Parse(tc.proxy)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := newFlareSolverr(server.URL, time.Second).Solve(context.Background(), "https://donor.test/", proxy); err != nil {
				t.Fatal(err)
			}
			got := <-captured
			if got.request.Proxy == nil {
				t.Fatal("solver request omitted proxy")
			}
			if got.request.Proxy.URL != tc.wantURL || got.headers.Get("X-Proxy-Server") != tc.wantURL {
				t.Fatalf("proxy url=%q header=%q want=%q", got.request.Proxy.URL, got.headers.Get("X-Proxy-Server"), tc.wantURL)
			}
			_, hasUser := got.headers[http.CanonicalHeaderKey("X-Proxy-Username")]
			_, hasPass := got.headers[http.CanonicalHeaderKey("X-Proxy-Password")]
			if tc.wantCreds {
				if got.request.Proxy.Username == nil || got.request.Proxy.Password == nil || *got.request.Proxy.Username != tc.wantUser || *got.request.Proxy.Password != tc.wantPass {
					t.Fatalf("json credentials=%v/%v want=%q/%q", got.request.Proxy.Username, got.request.Proxy.Password, tc.wantUser, tc.wantPass)
				}
				if !hasUser || !hasPass || got.headers.Get("X-Proxy-Username") != tc.wantUser || got.headers.Get("X-Proxy-Password") != tc.wantPass {
					t.Fatalf("header credentials username=%q present=%t password=%q present=%t", got.headers.Get("X-Proxy-Username"), hasUser, got.headers.Get("X-Proxy-Password"), hasPass)
				}
				if tc.wantPass == "" && !strings.Contains(string(got.raw), `"password":""`) {
					t.Fatalf("empty password omitted from json: %s", got.raw)
				}
			} else if got.request.Proxy.Username != nil || got.request.Proxy.Password != nil || hasUser || hasPass || strings.Contains(string(got.raw), "username") || strings.Contains(string(got.raw), "password") {
				t.Fatalf("unexpected credentials in request: raw=%s headers=%v", got.raw, got.headers)
			}
		})
	}
}

func TestFlareSolverrRejectsUnrepresentableProxyCredentials(t *testing.T) {
	for _, raw := range []string{
		"http://pear:%20tangerine%20@proxy.example:8080",
		"http://pear:tangerine%0A@proxy.example:8080",
		"http://pear:t%FF@proxy.example:8080",
		"http://%20pear:tangerine@proxy.example:8080",
	} {
		t.Run(raw, func(t *testing.T) {
			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				_, _ = io.WriteString(w, `{"status":"ok","solution":{"userAgent":"ua","cookies":[{"name":"cf_clearance","value":"pass"}]}}`)
			}))
			defer server.Close()
			proxy, err := url.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			_, err = newFlareSolverr(server.URL, time.Second).Solve(context.Background(), "https://donor.test/", proxy)
			if err == nil {
				t.Fatal("unrepresentable credentials accepted")
			}
			if hits.Load() != 0 || strings.Contains(err.Error(), "tangerine") {
				t.Fatalf("solver hits=%d error=%v", hits.Load(), err)
			}
		})
	}
}

func TestFlareSolverrDoesNotForwardProxyCredentialsOnRedirect(t *testing.T) {
	for _, status := range []int{http.StatusFound, http.StatusTemporaryRedirect} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var hits atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.WriteHeader(http.StatusNoContent)
			}))
			defer target.Close()
			solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, target.URL+"/collect", status)
			}))
			defer solver.Close()
			proxy, err := url.Parse("http://pear:tangerine@proxy.example:8080")
			if err != nil {
				t.Fatal(err)
			}
			_, err = newFlareSolverr(solver.URL, time.Second).Solve(context.Background(), "https://donor.test/", proxy)
			if err == nil {
				t.Fatal("redirect accepted")
			}
			if hits.Load() != 0 || strings.Contains(err.Error(), "tangerine") {
				t.Fatalf("redirect hits=%d error=%v", hits.Load(), err)
			}
		})
	}
}

func TestDiscoverStageLegacySolverRouteKeepsProxy(t *testing.T) {
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, `{"status":"ok","solution":{"status":200,"response":"fixture"}}`)
	}))
	defer solver.Close()
	endpoint, err := url.Parse("http://proxy.example:8080")
	if err != nil {
		t.Fatal(err)
	}
	run := diagnosticRun{routes: proxyRoutes{endpoints: map[string]*url.URL{"edge": endpoint}}, solver: solver.URL}
	for _, tc := range []struct {
		name      string
		proxy     string
		wantRoute string
	}{
		{name: "proxy route", proxy: "edge", wantRoute: "proxy:edge solver-owned"},
		{name: "direct route", wantRoute: "solver-owned"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			operation := Operation{Mode: "plain", TimeoutMS: 1000, Proxy: tc.proxy, Request: &Request{URL: "http://source.invalid/"}}
			report := run.discoverStage(context.Background(), "flaresolverr", "flaresolverr", operation, discoveryContentChecks{}, diagnosticSolver{})
			if len(report.Attempts) != 1 || report.Attempts[0].Outcome != "success" || report.Attempts[0].Route != tc.wantRoute {
				t.Fatalf("report=%+v", report)
			}
			if tc.proxy == "" {
				return
			}
			var view discoveryRoutes
			if got := view.label(report.Attempts[0]); got != "proxy 1 + FlareSolverr" {
				t.Fatalf("label=%q", got)
			}
			foundAlias := false
			for _, detail := range view.details(report.Attempts[0]) {
				if detail == "Proxy alias: edge" {
					foundAlias = true
				}
			}
			if !foundAlias {
				t.Fatalf("details=%v", view.details(report.Attempts[0]))
			}
		})
	}
}
