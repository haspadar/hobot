package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func assertPortableDiscoveryJSON(t *testing.T, data []byte) {
	t.Helper()
	for _, field := range []string{`"timeout_ms"`, `"idle_timeout_ms"`, `"retry"`} {
		if bytes.Contains(data, []byte(field)) {
			t.Fatalf("diagnostic field %s in %s", field, data)
		}
	}
}

func TestDiscoveryPortableExports(t *testing.T) {
	for _, target := range []string{"/pear", "/pear?q=hidden"} {
		t.Run(target, func(t *testing.T) {
			t.Setenv("HOBOT_REPORT_DIR", t.TempDir())
			t.Setenv("NO_COLOR", "1")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
			defer server.Close()
			config, err := loadConfiguration(configFile(t, `{"request_defaults":{"timeout_ms":4321,"idle_timeout_ms":789}}`))
			if err != nil {
				t.Fatal(err)
			}
			browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
			defer browser.Close()
			pool := newFingerprintPool()
			defer pool.close()
			run := diagnosticRun{browser: browser, capture: testBrowserHeaders, fingerprints: pool, budget: time.Second}
			report := run.discover(t.Context(), server.URL+target, nil, config.RequestDefaults)
			if report.Operation == nil || len(report.Attempts) != 3 {
				t.Fatalf("missing operations: %+v", report)
			}
			var out bytes.Buffer
			if err := writeDiscoveryReport(&out, report, true); err != nil {
				t.Fatal(err)
			}
			assertPortableDiscoveryJSON(t, out.Bytes())
			var decoded discoveryReport
			if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(decoded)
			if err != nil {
				t.Fatal(err)
			}
			assertPortableDiscoveryJSON(t, data)
			for _, item := range report.Attempts {
				if item.Operation == nil {
					continue
				}
				data, err := json.Marshal(item.Operation)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Contains(data, []byte(`"proxy":""`)) || item.Operation.Request.Headers["User-Agent"] != "Fixture/1" {
					t.Fatalf("lost route or headers: %s", data)
				}
				command, copied := discoveryCopyData(item)
				assertPortableDiscoveryJSON(t, []byte(command+copied+item.Command))
				if target == "/pear" && (command == "" || copied == "") {
					t.Fatal("missing clipboard export")
				}
			}
			out.Reset()
			tree := discoveryTree{started: time.Now()}
			if err := tree.printResults(&out, report); err != nil {
				t.Fatal(err)
			}
			assertPortableDiscoveryJSON(t, out.Bytes())
			data, err = os.ReadFile(filepath.Join(os.Getenv("HOBOT_REPORT_DIR"), "report.json"))
			if err != nil {
				t.Fatal(err)
			}
			assertPortableDiscoveryJSON(t, data)
			if target != "/pear" && (!bytes.Contains(data, []byte(`"operation_template"`)) || bytes.Contains(data, []byte("hidden"))) {
				t.Fatalf("unsafe template: %s", data)
			}
		})
	}
}

func TestExplicitOperationValuesStillSerialize(t *testing.T) {
	const input = `{"mode":"plain","proxy":"","timeout_ms":4321,"idle_timeout_ms":0,"retry":false,"request":{"method":"HEAD","url":"http://127.0.0.1/pear"}}`
	op, err := decodeOperation(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(op)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"timeout_ms":4321`, `"idle_timeout_ms":0`, `"retry":false`, `"method":"HEAD"`, `"proxy":""`} {
		if !bytes.Contains(data, []byte(field)) {
			t.Fatalf("explicit value missing %s: %s", field, data)
		}
	}
}

func TestPortableDiscoveryInheritsReceivingServiceDefaults(t *testing.T) {
	_, diagnostic := discoveryOperation("plain", "", "http://127.0.0.1/pear")
	diagnostic.TimeoutMS, diagnostic.IdleTimeoutMS = 4321, 789
	diagnostic.Retry, diagnostic.idleTimeoutSet = optionalBool{set: true}, true
	data, err := json.Marshal(discoveryPublicOperation(diagnostic))
	if err != nil {
		t.Fatal(err)
	}
	defaults := requestDefaults{TimeoutMS: 7654, IdleTimeoutMS: 321}
	op, err := decodeOperationWithDefaults(bytes.NewReader(data), &defaults)
	if err != nil {
		t.Fatal(err)
	}
	if op.TimeoutMS != 7654 || op.IdleTimeoutMS != 321 || op.Retry.set {
		t.Fatalf("receiver defaults not inherited: %+v", op)
	}
	next := &portableRetryFixture{}
	result, err := (retryFetcher{next: next}).Fetch(t.Context(), op)
	if err != nil || result.Status != 200 || next.calls != 2 {
		t.Fatalf("normal retry lost: %+v %v calls=%d", result, err, next.calls)
	}
}

type portableRetryFixture struct{ calls int }

func (f *portableRetryFixture) Fetch(_ context.Context, _ Operation) (Result, error) {
	f.calls++
	if f.calls == 1 {
		return Result{Status: 503}, nil
	}
	return Result{Status: 200, Body: "pear"}, nil
}
