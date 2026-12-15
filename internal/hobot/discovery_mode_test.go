package hobot

import (
	"context"
	"encoding/json"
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

func TestDiscoveryReplayBrowserModeCompatibility(t *testing.T) {
	dir := replayTestDirectory(t)
	for _, tc := range []struct {
		name          string
		version       int
		mode          string
		headed, valid bool
	}{
		{"legacy", 1, "", true, true}, {"headless", 2, "headless", false, true}, {"headed", 2, "headed", true, true},
		{"missing", 2, "", false, false}, {"unknown", 2, "auto", false, false}, {"legacy-conflict", 1, "headless", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := replayFixtureOperation("http://127.0.0.1/pear")
			o.Mode = "browser"
			o.Retry = optionalBool{}
			id, err := saveDiscoveryReplay(o, diagnosticSolver{})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, id+".json")
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var record discoveryReplay
			if err = json.Unmarshal(data, &record); err != nil {
				t.Fatal(err)
			}
			if record.Version != 2 || record.BrowserMode != "headless" {
				t.Fatalf("new record: %+v", record)
			}
			record.Version, record.BrowserMode = tc.version, tc.mode
			data, err = json.Marshal(record)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := readDiscoveryReplay(id)
			if (err == nil) != tc.valid {
				t.Fatalf("record validity error=%v", err)
			}
			if err == nil && got.headed() != tc.headed {
				t.Fatalf("headed=%v", got.headed())
			}
		})
	}
}

func TestDiscoverySavesActualBrowserMode(t *testing.T) {
	replayTestDirectory(t)
	for _, headed := range []bool{false, true} {
		t.Run(map[bool]string{false: "headless", true: "headed"}[headed], func(t *testing.T) {
			store := &discoveryReplayStore{}
			defer store.close()
			o := replayFixtureOperation("http://127.0.0.1/pear")
			o.Mode = "browser"
			o.Retry = optionalBool{}
			id, err := store.saveMode(o, diagnosticSolver{}, headed)
			if err != nil {
				t.Fatal(err)
			}
			got, err := readDiscoveryReplay(id)
			if err != nil {
				t.Fatal(err)
			}
			if got.headed() != headed {
				t.Fatalf("headed=%v want=%v", got.headed(), headed)
			}
		})
	}
}

func TestDiscoveryHeadlessCaptureAndPageIdentity(t *testing.T) {
	browserExecutable(t)
	// No real display and no Xvfb are needed. Do not execute a headed browser here.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	var hits atomic.Int32
	networkUA := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		networkUA <- r.UserAgent()
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<main id="ua"></main><script>document.getElementById('ua').textContent=navigator.userAgent</script>`)
	}))
	defer server.Close()
	run := diagnosticRun{}
	// Exercise the actual capture before CLI redaction. Only the private
	// loopback fixture is used here, so test failures can identify the stage.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	headers, err := run.captureBrowserHeaders(ctx, server.URL)
	if err != nil {
		t.Fatalf("headless header capture: %v", err)
	}
	if hits.Load() != 0 || run.closeDisplay != nil || len(run.display) != 0 {
		t.Fatal("capture sent request or acquired a display")
	}
	ua := headers["User-Agent"]
	if !strings.Contains(ua, "HeadlessChrome/") {
		t.Fatalf("headless identity missing: %q", ua)
	}
	browser := diagnosticChromium("", false)
	defer browser.Close()
	operation := Operation{Mode: "browser", TimeoutMS: 10000, Request: &Request{URL: server.URL, Headers: headers}, Steps: []Step{{Action: "wait_for", Selector: "#ua"}}}
	prepared, err := prepareOperation(operation)
	if err != nil {
		t.Fatal(err)
	}
	result, err := browser.Fetch(t.Context(), prepared.operation)
	if err != nil {
		t.Fatal(err)
	}
	gotUA := <-networkUA
	if !strings.Contains(result.Body, ua) || gotUA != ua {
		t.Fatalf("JS/network identity changed: body=%s network=%s captured=%s", result.Body, gotUA, ua)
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
