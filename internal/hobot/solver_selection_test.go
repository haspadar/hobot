package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNamedSolverServiceSelection(t *testing.T) {
	var first, second atomic.Int32
	solver := func(name string, hits *atomic.Int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			_, _ = fmt.Fprintf(w, `{"status":"ok","solution":{"cookies":[{"name":"cf_clearance","value":%q}],"userAgent":%q}}`, name, name)
		}))
	}
	a, b := solver("a", &first), solver("b", &second)
	defer a.Close()
	defer b.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/reject" {
			w.WriteHeader(403)
			return
		}
		_, _ = io.WriteString(w, r.UserAgent())
	}))
	defer source.Close()
	h, closeAll, err := assembleExecutors(solverConfig{baseURL: a.URL, named: []diagnosticSolver{{Name: "flaresolverr", URL: a.URL}, {Name: "byparr", URL: b.URL}}, timeout: time.Second, attempts: 1}, false, 20, 1024, hostCircuitConfig{}, proxyConfig{}, proxyRoutes{})
	if err != nil {
		t.Fatal(err)
	}
	defer closeAll()
	invoke := func(payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/fetch", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		return out
	}
	for _, name := range []string{"flaresolverr", "byparr", "flaresolverr", "byparr"} {
		out := invoke(fmt.Sprintf(`{"request":{"url":%q,"solver":%q}}`, source.URL, name))
		var result Result
		if err := json.Unmarshal(out.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		want := "a"
		if name == "byparr" {
			want = "b"
		}
		if out.Code != 200 || result.Body != want {
			t.Fatalf("%s: %d %s", name, out.Code, out.Body)
		}
	}
	service := httptest.NewServer(h)
	defer service.Close()
	for _, entry := range []diagnosticSolver{{Name: "flaresolverr", URL: a.URL}, {Name: "byparr", URL: b.URL}} {
		operation := Operation{Mode: "plain", Request: &Request{URL: source.URL}, TimeoutMS: 1000}
		beforeA, beforeB := first.Load(), second.Load()
		report := (diagnosticRun{}).discoverStage(t.Context(), "cloudflare", "cloudflare", operation, nil, entry)
		if len(report.Attempts) != 1 || report.Attempts[0].Command == "" {
			t.Fatalf("report=%+v", report)
		}
		if entry.Name == "flaresolverr" {
			if first.Load() != beforeA+1 || second.Load() != beforeB {
				t.Fatal("diagnostic selected the wrong solver endpoint")
			}
		} else if second.Load() != beforeB+1 || first.Load() != beforeA {
			t.Fatal("diagnostic selected the wrong solver endpoint")
		}
		item := report.Attempts[0]
		payload, err := json.Marshal(item.Operation)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(payload), "cloudflare") {
			t.Fatal(string(payload))
		}
		if out := invoke(string(payload)); out.Code != 200 {
			t.Fatal(out.Body)
		}
		command := strings.Replace(item.Command, "http://127.0.0.1:3030", service.URL, 1)
		output, err := exec.CommandContext(t.Context(), "sh", "-c", command).Output()
		if err != nil {
			t.Fatal(err)
		}
		var result Result
		if err := json.NewDecoder(bytes.NewReader(output)).Decode(&result); err != nil {
			t.Fatal(err)
		}
		want := "a"
		if entry.Name == "byparr" {
			want = "b"
		}
		if result.Body != want {
			t.Fatalf("curl=%s", output)
		}
	}

	if first.Load() != 2 || second.Load() != 2 {
		t.Fatalf("cache calls: %d %d", first.Load(), second.Load())
	}
	out := invoke(fmt.Sprintf(`{"requests":[{"url":%q,"solver":"flaresolverr"},{"url":%q,"solver":"byparr"}]}`, source.URL+"/reject", source.URL))
	if out.Code != 200 {
		t.Fatal(out.Body)
	}
	out = invoke(fmt.Sprintf(`{"request":{"url":%q,"solver":"flaresolverr"}}`, source.URL))
	if out.Code != 200 || first.Load() != 3 || second.Load() != 2 {
		t.Fatalf("eviction: %d %d %s", first.Load(), second.Load(), out.Body)
	}
	for _, fields := range []string{`"solver":"unknown"`, `"solver":"http://127.0.0.1"`, `"solver":"byparr","cloudflare":false`, `"solver":"byparr","cloudflare":true`, `"solver":""`, `"solver":null`, `"Solver":""`, `"Solver":null`, `"Cloudflare":false`, `"solver":"byparr","Cloudflare":false`, `"solver":"byparr","unknown":true`, `"solver":"byparr","solver":"flaresolverr"`} {
		out = invoke(fmt.Sprintf(`{"request":{"url":%q,%s}}`, source.URL, fields))
		if out.Code != 400 {
			t.Fatalf("%s: %d %s", fields, out.Code, out.Body)
		}
	}
	out = invoke(fmt.Sprintf(`{"request":{"url":%q}}`, source.URL))
	if out.Code != 200 || strings.Contains(out.Body.String(), `"body":"a"`) || strings.Contains(out.Body.String(), `"body":"b"`) {
		t.Fatal(out.Body)
	}
	if first.Load() != 3 || second.Load() != 2 {
		t.Fatal("unprotected request invoked solver")
	}
}

func TestServiceSolverConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, legacy string
		entries      []diagnosticSolver
		want         []diagnosticSolver
	}{
		{"defaults", managedFlareSolverr, shippedConfiguration().Diagnose.Solvers, shippedConfiguration().Diagnose.Solvers},
		{"disabled", "", shippedConfiguration().Diagnose.Solvers, []diagnosticSolver{{Name: "byparr", URL: managedByparr}}},
		{"override", "http://localhost:9000", []diagnosticSolver{{Name: "flaresolverr", URL: managedFlareSolverr}}, []diagnosticSolver{{Name: "flaresolverr", URL: "http://localhost:9000"}}},
		{"custom", "http://localhost:9000", []diagnosticSolver{{Name: "custom", URL: "http://localhost:9001"}}, []diagnosticSolver{{Name: "custom", URL: "http://localhost:9001"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := shippedConfiguration()
			c.Serve.FlareSolverr = tc.legacy
			c.Diagnose.Solvers = tc.entries
			got, _ := json.Marshal(serviceSolvers(c))
			want, _ := json.Marshal(tc.want)
			if string(got) != string(want) {
				t.Fatalf("%s != %s", got, want)
			}
		})
	}
}

func TestNamedSolverConcurrentIsolation(t *testing.T) {
	a := &blockingSolver{started: make(chan struct{}), release: make(chan struct{}), pass: Pass{UserAgent: "a"}}
	b := &blockingSolver{started: make(chan struct{}), release: make(chan struct{}), pass: Pass{UserAgent: "b"}}
	caches := []*cachedPass{newCachedPass(a), newCachedPass(b)}
	results := make(chan error, 4)
	for _, cache := range caches {
		for range 2 {
			go func() { _, err := cache.Solve(context.Background(), "https://fixture.invalid/", nil); results <- err }()
		}
	}
	<-a.started
	<-b.started
	close(a.release)
	close(b.release)
	for range 4 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if a.calls() != 1 || b.calls() != 1 {
		t.Fatalf("calls %d %d", a.calls(), b.calls())
	}
}

func TestComposeSolverAliases(t *testing.T) {
	c, err := loadConfiguration("../../docker/diagnose-compose.json")
	if err != nil {
		t.Fatal(err)
	}
	entries := serviceSolvers(c)
	if len(entries) != 2 {
		t.Fatalf("entries=%v", entries)
	}
	for i, want := range []diagnosticSolver{{Name: "flaresolverr", URL: "http://flaresolverr:8191"}, {Name: "byparr", URL: "http://byparr:8191"}} {
		if entries[i] != want {
			t.Fatalf("entry=%+v", entries[i])
		}
	}
	c.Serve.FlareSolverr = "http://localhost:9000"
	if serviceSolvers(c)[0].URL != "http://flaresolverr:8191" {
		t.Fatal("explicit named endpoint was replaced")
	}
	c.Diagnose.Solvers = nil
	if len(serviceSolvers(c)) != 0 {
		t.Fatal("disabled named solvers restored")
	}
}

func TestDiscoveryOverrideRejectsOccupiedAlias(t *testing.T) {
	c := shippedConfiguration()
	c.Diagnose.Solvers = []diagnosticSolver{{Name: "flag", URL: "http://localhost:9000"}}
	if _, err := discoverySolverOverride(c, "http://localhost:9001"); err == nil {
		t.Fatal("conflicting flag alias accepted")
	}
	entry, err := discoverySolverOverride(c, "http://localhost:9000")
	if err != nil || entry.Name != "flag" {
		t.Fatalf("entry=%+v err=%v", entry, err)
	}
}
