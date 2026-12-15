package hobot

import (
	"bytes"
	"encoding/json"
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
)

func replayFixtureOperation(target string) Operation {
	return Operation{Mode: "plain", TimeoutMS: 1000, timeoutSet: true, Retry: optionalBool{set: true}, Request: &Request{URL: target, Headers: map[string]string{"User-Agent": "Replay/1", "Accept": "text/html"}}}
}

func replayTestDirectory(t *testing.T) string {
	t.Helper()
	setDiagnosticConfig(t, `{"diagnose":{"solvers":[]}}`)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "hobot", "replays")
}

func TestDiscoveryReplayPreservesVariants(t *testing.T) {
	replayTestDirectory(t)
	for _, variant := range []string{"plain", "tls_fingerprint", "browser"} {
		t.Run(variant, func(t *testing.T) {
			o := replayFixtureOperation("http://127.0.0.1:1/page")
			if variant == "tls_fingerprint" {
				o.TLSFingerprint = "chrome_154"
			}
			if variant == "browser" {
				o.Mode = "browser"
				o.Retry = optionalBool{}
			}
			id, err := saveDiscoveryReplay(o, diagnosticSolver{})
			if err != nil {
				t.Fatal(err)
			}
			record, err := readDiscoveryReplay(id)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(record.Operation, o) {
				t.Fatalf("got %#v want %#v", record.Operation, o)
			}
		})
	}
}

func TestDiscoveryReplayFetchPreservesHeadersAndProxy(t *testing.T) {
	replayTestDirectory(t)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "Replay/1" || r.URL.Host != "target.invalid" {
			t.Errorf("unexpected replay request %s %s", r.UserAgent(), r.URL)
		}
		_, _ = io.WriteString(w, "through proxy")
	}))
	defer proxy.Close()
	configDir, _ := os.UserConfigDir()
	data := `{"proxies":{"west":"` + proxy.URL + `"},"diagnose":{"solvers":[]}}`
	if err := os.WriteFile(filepath.Join(configDir, "hobot", "diagnose.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	o := replayFixtureOperation("http://target.invalid/page")
	o.Proxy = "west"
	id, err := saveDiscoveryReplay(o, diagnosticSolver{})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := fetchCommand([]string{"--replay", id}, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "through proxy" {
		t.Fatal(out.String())
	}
}

func TestDiscoveryReplayRejectsUnsafeOperations(t *testing.T) {
	dir := replayTestDirectory(t)
	for _, mutate := range []func(*Operation){
		func(o *Operation) { o.Request.URL += "?q=hidden" },
		func(o *Operation) { o.Request.Headers["Cookie"] = "secret" },
		func(o *Operation) { o.Request.Body = json.RawMessage(`"secret"`) },
		func(o *Operation) { o.Request.Method = "POST" },
	} {
		o := replayFixtureOperation("http://127.0.0.1/page")
		mutate(&o)
		if _, err := saveDiscoveryReplay(o, diagnosticSolver{}); err == nil {
			t.Fatal("unsafe operation saved")
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("unsafe operation created replay directory")
	}
}

func TestDiscoveryReplayFilesAndExpiry(t *testing.T) {
	dir := replayTestDirectory(t)
	id, err := saveDiscoveryReplay(replayFixtureOperation("http://127.0.0.1/page"), diagnosticSolver{})
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, id+".json")
	fileInfo, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if fileInfo.Mode().Perm() != 0600 || dirInfo.Mode().Perm() != 0700 {
		t.Fatal("replay permissions")
	}
	if _, err := readDiscoveryReplay("../" + id); err == nil {
		t.Fatal("accepted path traversal")
	}
	if _, err := readDiscoveryReplay(strings.Repeat("a", 24)); err == nil {
		t.Fatal("accepted missing record")
	}
	if err := os.Chmod(name, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readDiscoveryReplay(id); err == nil {
		t.Fatal("accepted public record")
	}
	if err := os.Chmod(name, 0600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var record discoveryReplay
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	record.Created = time.Now().Add(-discoveryReplayLifetime - time.Hour)
	data, err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readDiscoveryReplay(id); err == nil {
		t.Fatal("accepted expired record")
	}
	if _, err := saveDiscoveryReplay(replayFixtureOperation("http://127.0.0.1/next"), diagnosticSolver{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("expired record survived cleanup")
	}
}

func TestDiscoveryReplayRejectsSymlinks(t *testing.T) {
	dir := replayTestDirectory(t)
	id, err := saveDiscoveryReplay(replayFixtureOperation("http://127.0.0.1/page"), diagnosticSolver{})
	if err != nil {
		t.Fatal(err)
	}
	other := strings.Repeat("b", 24)
	if err := os.Symlink(filepath.Join(dir, id+".json"), filepath.Join(dir, other+".json")); err != nil {
		t.Fatal(err)
	}
	if _, err := readDiscoveryReplay(other); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestDiscoveryReplayUsesExactSolver(t *testing.T) {
	replayTestDirectory(t)
	o := replayFixtureOperation("http://127.0.0.1/page")
	o.Request.Cloudflare = true
	selected := diagnosticSolver{Name: "second", URL: "http://127.0.0.1:8192"}
	id, err := saveDiscoveryReplay(o, selected)
	if err != nil {
		t.Fatal(err)
	}
	record, err := readDiscoveryReplay(id)
	if err != nil {
		t.Fatal(err)
	}
	c := shippedConfiguration()
	c.Diagnose.Solvers = []diagnosticSolver{{Name: "first", URL: "http://127.0.0.1:8191"}, selected}
	got, err := replaySolver(record, c)
	if err != nil || got != selected.URL {
		t.Fatalf("solver=%q err=%v", got, err)
	}
	c.Diagnose.Solvers[1].URL = "http://127.0.0.1:8193"
	if _, err := replaySolver(record, c); err == nil {
		t.Fatal("accepted changed solver")
	}
	c.Diagnose.Solvers = c.Diagnose.Solvers[:1]
	if _, err := replaySolver(record, c); err == nil {
		t.Fatal("accepted missing solver")
	}
	if _, err := saveDiscoveryReplay(o, diagnosticSolver{URL: selected.URL}); err == nil {
		t.Fatal("accepted unnamed override")
	}
}

func TestCompactReplayListFiltersResults(t *testing.T) {
	dir := replayTestDirectory(t)
	o := replayFixtureOperation("http://127.0.0.1/page")
	var out bytes.Buffer
	report := discoveryReport{Attempts: []discoveryAttempt{
		{Method: "plain", Route: "direct", SourceStatus: 200, Outcome: "success", Operation: &o, Command: "curl safe"},
		{Method: "plain", SourceStatus: 200, Outcome: "content_mismatch"},
		{Method: "plain", SourceStatus: 201, Outcome: "success", Operation: &o, Command: "curl safe"},
		{Method: "plain", SourceStatus: 200, Outcome: "success", Operation: &o},
	}}
	if _, err := io.WriteString(&out, strings.Join(prepareDiscoveryReplay(report), "\n")); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "hobot fetch --replay") != 1 || strings.Contains(out.String(), "curl") {
		t.Fatal(out.String())
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("files=%v err=%v", files, err)
	}
}

func TestDiscoveryReplayFetchUsesSecondSolver(t *testing.T) {
	replayTestDirectory(t)
	firstHits, secondHits := 0, 0
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { firstHits++; w.WriteHeader(500) }))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		secondHits++
		_, _ = io.WriteString(w, `{"status":"ok","solution":{"cookies":[{"name":"cf_clearance","value":"fixture"}],"userAgent":"Solver/2"}}`)
	}))
	defer second.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("cf_clearance")
		if err != nil || cookie.Value != "fixture" || r.UserAgent() != "Solver/2" {
			w.WriteHeader(403)
			return
		}
		_, _ = io.WriteString(w, "second solver")
	}))
	defer source.Close()
	c := shippedConfiguration()
	c.Diagnose.Solvers = []diagnosticSolver{{Name: "first", URL: first.URL}, {Name: "second", URL: second.URL}}
	data, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	configDir, _ := os.UserConfigDir()
	if err := os.WriteFile(filepath.Join(configDir, "hobot", "diagnose.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	o := replayFixtureOperation(source.URL)
	o.Request.Cloudflare = true
	id, err := saveDiscoveryReplay(o, c.Diagnose.Solvers[1])
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := fetchCommand([]string{"--replay", id}, &out); err != nil {
		t.Fatal(err)
	}
	if firstHits != 0 || secondHits != 1 || out.String() != "second solver" {
		t.Fatalf("first=%d second=%d body=%s", firstHits, secondHits, &out)
	}
}

func TestDiscoveryReplayFetchBrowserRenders(t *testing.T) {
	browserExecutable(t)
	replayTestDirectory(t)
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != "Replay/1" {
			t.Errorf("unexpected UA %q", r.UserAgent())
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<main id="ready"></main><script>document.getElementById('ready').textContent=['rendered','pear'].join(' ')</script>`)
	}))
	defer source.Close()
	o := replayFixtureOperation(source.URL)
	o.Mode = "browser"
	o.Retry = optionalBool{}
	o.TimeoutMS = 5000
	id, err := saveDiscoveryReplay(o, diagnosticSolver{})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := fetchCommand([]string{"--replay", id}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ">rendered pear</main>") {
		t.Fatal(out.String())
	}
}

func TestDiscoveryReplayEmptyIDNeverFallsBackToGET(t *testing.T) {
	replayTestDirectory(t)
	var hits atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); _, _ = io.WriteString(w, "pear") }))
	defer source.Close()
	for _, args := range [][]string{{"--replay=", source.URL}, {"--replay", "", source.URL}, {"--replay="}, {"--replay", strings.Repeat("a", 24), "--replay=", source.URL}} {
		var out bytes.Buffer
		if err := fetchCommand(args, &out); err == nil {
			t.Fatalf("accepted empty replay: %v", args)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("empty replay made %d source requests", hits.Load())
	}
}

func TestDiscoveryReplayRepeatedPreparationPreservesExplicitOptions(t *testing.T) {
	replayTestDirectory(t)
	var operation Operation
	input := `{"mode":"plain","request":{"url":"http://127.0.0.1:1/page"},"timeout_ms":1000,"idle_timeout_ms":0,"retry_policy":{"attempts":2,"backoff_ms":1,"errors":[]}}`
	if err := json.Unmarshal([]byte(input), &operation); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		prepared, err := prepareOperation(operation)
		if err != nil {
			t.Fatal(err)
		}
		id, err := saveDiscoveryReplay(prepared.operation, diagnosticSolver{})
		if err != nil {
			t.Fatal(err)
		}
		record, err := readDiscoveryReplay(id)
		if err != nil {
			t.Fatal(err)
		}
		operation = record.Operation
		defaults := requestDefaults{TimeoutMS: 1000, IdleTimeoutMS: 700}
		defaults.apply(&operation)
		if operation.IdleTimeoutMS != 0 || !operation.idleTimeoutSet || operation.RetryPolicy == nil || operation.RetryPolicy.Errors == nil || len(operation.RetryPolicy.Errors) != 0 {
			t.Fatalf("replay lost explicit options: %+v", operation)
		}
	}
}

func TestDiscoveryReplayLifetimeStartsAtEachSave(t *testing.T) {
	replayTestDirectory(t)
	store := &discoveryReplayStore{}
	defer store.close()
	o := replayFixtureOperation("http://127.0.0.1/pear")
	if _, err := store.save(o, diagnosticSolver{}); err != nil {
		t.Fatal(err)
	}
	before := time.Now().UTC()
	id, err := store.save(o, diagnosticSolver{})
	if err != nil {
		t.Fatal(err)
	}
	record, err := readDiscoveryReplay(id)
	if err != nil {
		t.Fatal(err)
	}
	if record.Created.Before(before) {
		t.Fatalf("record predates its save: created=%s before=%s", record.Created, before)
	}
}
