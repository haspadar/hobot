package hobot

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiscoveryCaptureAndNativeBrowserIdentities(t *testing.T) {
	browserExecutable(t)
	if runtime.GOOS != "linux" {
		t.Skip("browser fixtures run in Linux Docker")
	}
	for _, mode := range []string{"preferred", "fallback", "explicit"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("DISPLAY", "")
			t.Setenv("WAYLAND_DISPLAY", "")
			if mode == "fallback" {
				dir := t.TempDir()
				if err := os.WriteFile(filepath.Join(dir, "xvfb-run"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
			var hits atomic.Int32
			networkUA := make(chan string, 8)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/" {
					return
				}
				hits.Add(1)
				networkUA <- r.UserAgent()
				w.Header().Set("Content-Type", "text/html")
				_, _ = io.WriteString(w, `<main id="ua"></main><script>document.getElementById('ua').textContent=navigator.userAgent</script>`)
			}))
			defer server.Close()
			run := diagnosticRun{headed: mode == "explicit"}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			headers, err := run.captureBrowserHeaders(ctx, server.URL)
			if run.closeDisplay != nil {
				defer run.closeDisplay()
			}
			if err != nil {
				t.Fatal(err)
			}
			ua := headers["User-Agent"]
			if ua == "" || strings.Contains(ua, "HeadlessChrome/") != (mode == "fallback") {
				t.Fatalf("capture identity: %q", ua)
			}
			if hits.Load() != 0 {
				t.Fatal("capture contacted fixture")
			}
			if mode != "explicit" && (run.closeDisplay != nil || len(run.display) != 0) {
				t.Fatal("capture retained a display")
			}
			// Each browser keeps its own native network and JavaScript identity,
			// independent of the headers captured for plain transports.
			modes := []bool{false, true}
			if mode == "fallback" {
				modes = []bool{false}
			}
			for _, headed := range modes {
				env := []string(nil)
				if headed {
					var closeDisplay func()
					env, closeDisplay, err = virtualDisplay(ctx)
					if err != nil {
						t.Fatal(err)
					}
					defer closeDisplay()
				}
				browser := diagnosticChromium("", headed, env...)
				operation := Operation{Mode: "browser", TimeoutMS: 10000, Request: &Request{URL: server.URL}, Steps: []Step{{Action: "wait_for", Selector: "#ua"}}}
				prepared, err := prepareOperation(operation)
				if err != nil {
					t.Fatal(err)
				}
				result, err := browser.Fetch(ctx, prepared.operation)
				browser.Close()
				if err != nil {
					t.Fatal(err)
				}
				got := <-networkUA
				if !strings.Contains(result.Body, got) || strings.Contains(got, "HeadlessChrome/") == headed {
					t.Fatalf("native identity mismatch: %q %s", got, result.Body)
				}
			}
			if hits.Load() != int32(len(modes)) {
				t.Fatalf("unexpected source requests: %d", hits.Load())
			}
		})
	}
}

func TestDiagnosticBrowserLaunchMode(t *testing.T) {
	for _, headed := range []bool{false, true} {
		t.Run(map[bool]string{false: "headless", true: "headed"}[headed], func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "arguments")
			executable := filepath.Join(dir, "capture-browser")
			t.Setenv("HOBOT_TEST_ARGUMENTS", path)
			if err := os.WriteFile(executable, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$HOBOT_TEST_ARGUMENTS\"\nexit 1\n"), 0700); err != nil {
				t.Fatal(err)
			}
			if runtime.GOOS == "linux" {
				// A distribution launcher can be present without a usable browser.
				// Both modes must choose the full Chrome installation first.
				t.Setenv("PATH", dir)
				if err := os.Rename(executable, filepath.Join(dir, "google-chrome")); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "chromium"), []byte("#!/bin/sh\necho launcher > \"$HOBOT_TEST_ARGUMENTS\"\nexit 1\n"), 0700); err != nil {
					t.Fatal(err)
				}
				executable = ""
			}
			// This captures allocator flags and exits; it never opens a real window.
			browser := diagnosticChromium(executable, headed)
			defer browser.Close()
			if _, err := browser.Fetch(t.Context(), Operation{}); err == nil {
				t.Fatal("capture executable unexpectedly succeeded")
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) == "launcher\n" {
				t.Fatal("picked chromium launcher over full Chrome")
			}
			if strings.Contains(string(data), "--headless\n") == headed {
				t.Fatalf("wrong launch mode: %s", data)
			}
			if strings.Contains(string(data), "--user-agent") {
				t.Fatalf("diagnostics rewrote browser identity: %s", data)
			}
		})
	}
}

func TestDiscoveryBrowserStagesKeepNativeHeaders(t *testing.T) {
	browserExecutable(t)
	if runtime.GOOS != "linux" {
		t.Skip("browser fixtures run in Linux Docker")
	}
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	var hits atomic.Int32
	uas := make(chan string, 8)
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			return
		}
		hits.Add(1)
		uas <- r.UserAgent()
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<main>pear</main>`)
	}))
	defer fixture.Close()
	pool := newFingerprintPool()
	defer pool.close()
	run := diagnosticRun{bothBrowsers: true, fingerprints: pool, budget: 20 * time.Second}
	report := run.discover(t.Context(), fixture.URL, nil, requestDefaults{TimeoutMS: 10000})
	if len(report.Attempts) != 4 || hits.Load() != 4 {
		t.Fatalf("attempts=%+v hits=%d", report.Attempts, hits.Load())
	}
	for i, method := range []string{"plain", "tls_fingerprint", "browser", "browser_headed"} {
		item := report.Attempts[i]
		if item.Method != method || item.Outcome != "success" || item.Operation == nil {
			t.Fatalf("attempt=%+v", item)
		}
		ua := <-uas
		if strings.Contains(ua, "HeadlessChrome/") != (method == "browser") {
			t.Fatalf("%s identity=%q", method, ua)
		}
		if i >= 2 && len(item.Operation.Request.Headers) != 0 {
			t.Fatal("browser stage received captured headers")
		}
	}
}

func TestExplicitHeadedCaptureDoesNotFallBack(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux display startup")
	}
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "xvfb-run"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	run := diagnosticRun{headed: true}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if headers, err := run.captureBrowserHeaders(ctx, "http://127.0.0.1:1/"); err == nil || headers != nil {
		t.Fatalf("unexpected fallback: %v %v", headers, err)
	}
}
