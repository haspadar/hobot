package hobot

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverRedirectReport(t *testing.T) {
	for _, mode := range []string{"chain", "refusal", "error", "loop", "query", "unchanged", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					t.Error("credential crossed origin")
				}
				if mode == "error" {
					panic(http.ErrAbortHandler)
				}
				_, _ = w.Write([]byte("pear"))
			}))
			defer final.Close()
			finalURL := strings.Replace(final.URL, "127.0.0.1", "localhost", 1)
			if mode == "query" {
				finalURL += "/?token=hidden"
			}
			var source *httptest.Server
			source = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch mode {
				case "unchanged":
					_, _ = w.Write([]byte("pear"))
				case "invalid":
					http.Redirect(w, r, "ftp://localhost/file", http.StatusFound)
				case "refusal":
					w.WriteHeader(403)
				case "loop":
					http.Redirect(w, r, source.URL, http.StatusFound)
				default:
					if r.URL.Path == "/middle" {
						http.Redirect(w, r, finalURL, http.StatusFound)
					} else {
						http.Redirect(w, r, source.URL+"/middle", http.StatusMovedPermanently)
					}
				}
			}))
			defer source.Close()
			op := Operation{Mode: "plain", TimeoutMS: 1000, Request: &Request{URL: source.URL, Headers: map[string]string{"Authorization": "secret"}}}
			report := (diagnosticRun{}).discoverStage(t.Context(), "plain", "plain", op, nil, diagnosticSolver{})
			a := report.Attempts[0]
			if mode == "chain" || mode == "query" {
				if report.confirmedTarget != finalURL || len(a.Hops) != 3 || a.Hops[0].Status != 301 || a.Hops[1].Status != 302 || a.Hops[2].Status != 200 || a.Operation.Request.URL != diagnosticURL(finalURL) {
					t.Fatalf("report=%+v attempt=%+v", report, a)
				}
				if mode == "query" && a.Command != "" {
					t.Fatal("redacted replay exposed")
				}
				if a.Operation.Request.Headers["Authorization"] != "" {
					t.Fatal("credential in replay")
				}
				if mode == "chain" && !strings.Contains(a.Command, finalURL) {
					t.Fatal(a.Command)
				}
			} else if report.confirmedTarget != "" || a.FinalURL != "" {
				t.Fatalf("unconfirmed target: %+v", a)
			}
		})
	}
}

func TestDiscoverRedirectRevisitsEarlierRoute(t *testing.T) {
	var original, landed int
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { landed++; _, _ = w.Write([]byte("pear")) }))
	defer final.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		original++
		http.Redirect(w, r, strings.Replace(final.URL, "127.0.0.1", "localhost", 1), http.StatusFound)
	}))
	defer source.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.String(), source.URL) {
			w.WriteHeader(403)
			return
		}
		landed++
		_, _ = w.Write([]byte("pear"))
	}))
	defer proxy.Close()
	endpoint, _ := url.Parse(proxy.URL)
	pool := newFingerprintPool()
	defer pool.close()
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
	defer browser.Close()
	run := diagnosticRun{browser: browser, fingerprints: pool, routes: proxyRoutes{endpoints: map[string]*url.URL{"fixture": endpoint}}}
	report := run.discoverRoutes(t.Context(), source.URL, nil, requestDefaults{TimeoutMS: 1000}, []string{"fixture", ""}, nil)
	if len(report.Attempts) != 7 || original != 1 {
		t.Fatalf("original=%d landed=%d attempts=%+v", original, landed, report.Attempts)
	}
	if report.Attempts[2].Method != "plain" || report.Attempts[2].Route != "proxy:fixture" || report.Attempts[2].Operation.Request.URL != strings.Replace(final.URL, "127.0.0.1", "localhost", 1) {
		t.Fatalf("attempt=%+v", report.Attempts[2])
	}
}

func TestDiscoverLateRedirectReplacesReplay(t *testing.T) {
	var calls int
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			calls++
			if calls > 1 {
				http.Redirect(w, r, "/listing", http.StatusFound)
				return
			}
		}
		_, _ = w.Write([]byte("pear"))
	}))
	defer source.Close()
	pool := newFingerprintPool()
	defer pool.close()
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing-browser"))
	defer browser.Close()
	run := diagnosticRun{fingerprints: pool, browser: browser}
	report := run.discoverRoutes(t.Context(), source.URL+"/start", nil, requestDefaults{TimeoutMS: 1000}, []string{""}, nil)
	if report.Operation == nil || report.Operation.Request.URL != source.URL+"/listing" || !report.Attempts[0].Superseded || report.Attempts[0].Command != "" || report.Attempts[0].Operation != nil {
		t.Fatalf("report=%+v attempts=%+v", report, report.Attempts)
	}
}
