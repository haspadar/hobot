package hobot

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiscoverBrowserGuardProgression(t *testing.T) {
	for _, guard := range []struct {
		outcome string
		script  string
	}{
		{"unsafe_method_blocked", `fetch('/write',{method:'DELETE'}).catch(()=>{})`},
		{"child_target_blocked", `window.open('/popup')`},
	} {
		for _, exhausted := range []bool{false, true} {
			name := guard.outcome + "/direct_success"
			if exhausted {
				name = guard.outcome + "/exhausted"
			}
			t.Run(name, func(t *testing.T) {
				var deletes atomic.Int32
				page := func(blocked bool) http.HandlerFunc {
					return func(w http.ResponseWriter, r *http.Request) {
						if r.Method == http.MethodDelete {
							deletes.Add(1)
							return
						}
						w.Header().Set("Content-Type", "text/html")
						_, _ = io.WriteString(w, `<!doctype html><main id="ready">Loading</main><script>`)
						if blocked {
							_, _ = io.WriteString(w, guard.script+";")
						}
						_, _ = io.WriteString(w, `document.querySelector('#ready').textContent='Route'+' ready';</script>`)
					}
				}
				proxy := httptest.NewServer(page(true))
				defer proxy.Close()
				source := httptest.NewServer(page(exhausted))
				defer source.Close()
				routes, err := (proxyConfig{Proxies: map[string]string{"guarded": proxy.URL}}).routes()
				if err != nil {
					t.Fatal(err)
				}
				run := diagnosticTestRun(t, routes)
				defer run.fingerprints.close()
				run.capture = testBrowserHeaders
				run.browser = diagnosticWarmBrowser(t)
				run.budget = 30 * time.Second
				run.discoveryPolicy.ProxyLimit = new(1)
				run.discoveryPolicy.DirectLast = true
				report := run.discover(t.Context(), source.URL, parsedContentChecks(t, "--contains=Route ready"), requestDefaults{TimeoutMS: 5000})
				want := []discoveryAttempt{
					{Method: "plain", Route: "proxy:guarded", SourceStatus: 200, Outcome: "content_mismatch", ContentCheckFailed: "--contains #1"},
					{Method: "plain", Route: "direct", SourceStatus: 200, Outcome: "content_mismatch", ContentCheckFailed: "--contains #1"},
					{Method: "tls_fingerprint", Route: "proxy:guarded", Outcome: "error"},
					{Method: "tls_fingerprint", Route: "direct", SourceStatus: 200, Outcome: "content_mismatch", ContentCheckFailed: "--contains #1"},
					{Method: "browser", Route: "proxy:guarded", SourceStatus: 200, Outcome: guard.outcome},
					{Method: "browser", Route: "direct", SourceStatus: 200, Outcome: "success"},
				}
				if exhausted {
					want[5].Outcome = guard.outcome
				}
				if guard.outcome == "unsafe_method_blocked" {
					want = want[:5]
					if report.StopReason != "unsafe_method_blocked" {
						t.Fatalf("report=%+v", report)
					}
				} else if !exhausted {
					if report.Attempts[len(report.Attempts)-1].Command == "" {
						t.Fatal("success has no command")
					}
					want[5].Operation = report.Attempts[len(report.Attempts)-1].Operation
					want[5].Command = report.Attempts[len(report.Attempts)-1].Command
				}
				if !reflect.DeepEqual(report.Attempts, want) {
					t.Fatalf("attempts=%+v, want %+v", report.Attempts, want)
				}
				if deletes.Load() != 0 {
					t.Fatalf("blocked DELETE reached fixture: %d", deletes.Load())
				}
				if guard.outcome == "unsafe_method_blocked" {
					return
				}
				if exhausted {
					if report.StopReason != "no_match" || report.Method != "" || report.Operation != nil {
						t.Fatalf("report=%+v", report)
					}
				} else if report.StopReason != "" || report.Method != "browser" || report.Operation == nil || report.Operation.Proxy != "" {
					t.Fatalf("report=%+v", report)
				}
			})
		}
	}
}

func TestDiscoverBrowserPreflight(t *testing.T) {
	browser := diagnosticWarmBrowser(t)
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			var options, requests atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Access-Control-Allow-Origin", "*")
				w.Header().Set("Access-Control-Allow-Headers", "X-Fixture")
				w.Header().Set("Access-Control-Allow-Methods", method)
				if r.Method == http.MethodOptions {
					options.Add(1)
					w.WriteHeader(http.StatusNoContent)
					return
				}
				requests.Add(1)
				_, _ = io.WriteString(w, "pear")
			}))
			defer target.Close()
			page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				_, _ = io.WriteString(w, `<main>Fixture</main><script>const req=new XMLHttpRequest();req.open('`+method+`','`+target.URL+`',false);req.setRequestHeader('X-Fixture','1');req.send()</script>`)
			}))
			defer page.Close()
			transport, operation := discoveryOperation("browser", "", page.URL)
			operation.TimeoutMS = 5000
			report := (diagnosticRun{browser: browser}).discoverStage(t.Context(), "browser", transport, operation, nil, diagnosticSolver{})
			if options.Load() == 0 {
				t.Fatalf("no preflight: %+v", report)
			}
			if method == http.MethodDelete {
				if requests.Load() != 0 || report.StopReason != "unsafe_method_blocked" {
					t.Fatalf("writes=%d report=%+v", requests.Load(), report)
				}
			} else if requests.Load() == 0 || report.Method != "browser" || report.StopReason != "" {
				t.Fatalf("reads=%d report=%+v", requests.Load(), report)
			}
		})
	}
}
