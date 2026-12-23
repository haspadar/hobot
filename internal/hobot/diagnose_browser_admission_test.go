package hobot

import (
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"
)

func TestDiagnosticBrowserLoadsRefusalPageResource(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("browser fixtures run in Linux Docker")
	}
	for _, mode := range []string{"headless", "headed"} {
		for _, refusal := range []struct {
			name      string
			status    int
			challenge bool
		}{
			{"unauthorized", 401, false},
			{"forbidden", 403, false},
			{"challenge header", 200, true},
		} {
			t.Run(mode+"/"+refusal.name, func(t *testing.T) {
				var documents, styles atomic.Int32
				fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/notice.css" {
						styles.Add(1)
						w.Header().Set("Content-Type", "text/css")
						_, _ = io.WriteString(w, "main { color: black }")
						return
					}
					if r.URL.Path != "/" {
						return
					}
					documents.Add(1)
					w.Header().Set("Content-Type", "text/html")
					if refusal.challenge {
						w.Header().Set("Cf-Mitigated", "challenge")
					}
					w.WriteHeader(refusal.status)
					_, _ = io.WriteString(w, `<!doctype html><link rel="stylesheet" href="/notice.css"><main>Access unavailable</main>`)
				}))
				defer fixture.Close()
				run := diagnosticTestRun(t, proxyRoutes{})
				run.browser = diagnosticWarmBrowser(t)
				operation := Operation{Mode: "browser", BrowserMode: mode, TimeoutMS: 10000, Request: &Request{URL: fixture.URL}}
				report := run.discoverStage(t.Context(), "browser", "browser", operation, nil, diagnosticSolver{})
				if documents.Load() != 1 || styles.Load() != 1 {
					t.Errorf("documents=%d styles=%d", documents.Load(), styles.Load())
				}
				if len(report.Attempts) != 1 {
					t.Fatalf("report=%+v", report)
				}
				item := report.Attempts[0]
				if item.Outcome != "refusal" || item.SourceStatus != refusal.status || item.Operation != nil || item.Command != "" {
					t.Fatalf("attempt=%+v", item)
				}
			})
		}
	}
}

func TestDiagnosticBrowserUnsafeRemainsStickyAfterRefusal(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("browser fixtures run in Linux Docker")
	}
	for _, mode := range []string{"headless", "headed"} {
		t.Run(mode, func(t *testing.T) {
			var unsafe, after atomic.Int32
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/erase":
					unsafe.Add(1)
				case "/after":
					after.Add(1)
				case "/":
					w.Header().Set("Content-Type", "text/html")
					w.WriteHeader(http.StatusForbidden)
					_, _ = io.WriteString(w, `<!doctype html><script>
					for (const [method, path] of [['DELETE', '/erase'], ['GET', '/after']]) {
					  try { const r = new XMLHttpRequest(); r.open(method, path, false); r.send(); } catch (_) {}
					}
					</script><main>Access unavailable</main>`)
				}
			}))
			defer fixture.Close()
			run := diagnosticTestRun(t, proxyRoutes{})
			run.browser = diagnosticWarmBrowser(t)
			operation := Operation{Mode: "browser", BrowserMode: mode, TimeoutMS: 10000, Request: &Request{URL: fixture.URL}}
			report := run.discoverStage(t.Context(), "browser", "browser", operation, nil, diagnosticSolver{})
			if len(report.Attempts) != 1 {
				t.Fatalf("report=%+v", report)
			}
			if unsafe.Load() != 0 || after.Load() != 0 || report.Attempts[0].Outcome != "unsafe_method_blocked" || report.StopReason != "unsafe_method_blocked" {
				t.Fatalf("unsafe=%d after=%d report=%+v", unsafe.Load(), after.Load(), report)
			}
		})
	}
}
