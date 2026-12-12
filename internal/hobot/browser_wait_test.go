package hobot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBrowserWaitValidation(t *testing.T) {
	for _, test := range []struct {
		name, mode, step string
		valid            bool
	}{
		{"minimum", "browser", `{"action":"wait","duration_ms":1}`, true},
		{"maximum", "browser", `{"action":"wait","duration_ms":30000}`, true},
		{"missing", "browser", `{"action":"wait"}`, false},
		{"null", "browser", `{"action":"wait","duration_ms":null}`, false},
		{"zero", "browser", `{"action":"wait","duration_ms":0}`, false},
		{"negative", "browser", `{"action":"wait","duration_ms":-1}`, false},
		{"over limit", "browser", `{"action":"wait","duration_ms":30001}`, false},
		{"fraction", "browser", `{"action":"wait","duration_ms":1.5}`, false},
		{"string", "browser", `{"action":"wait","duration_ms":"4000"}`, false},
		{"boolean", "browser", `{"action":"wait","duration_ms":true}`, false},
		{"selector", "browser", `{"action":"wait","duration_ms":1,"selector":"h1"}`, false},
		{"response", "browser", `{"action":"wait","duration_ms":1,"wait_for_response":{"method":"GET","url":"http://127.0.0.1/","save_as":"item"}}`, false},
		{"click duration", "browser", `{"action":"click","selector":"a","duration_ms":1}`, false},
		{"wait_for duration", "browser", `{"action":"wait_for","selector":"main","duration_ms":0}`, false},
		{"plain", "plain", `{"action":"wait","duration_ms":1}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := decodeOperation(strings.NewReader(fmt.Sprintf(`{"mode":%q,"request":{"url":"http://127.0.0.1/"},"steps":[%s]}`, test.mode, test.step)))
			if (err == nil) != test.valid {
				t.Fatalf("valid=%v err=%v", test.valid, err)
			}
		})
	}
	t.Run("step limit", func(t *testing.T) {
		steps := strings.TrimSuffix(strings.Repeat(`{"action":"wait","duration_ms":1},`, 17), ",")
		if _, err := decodeOperation(strings.NewReader(`{"mode":"browser","request":{"url":"http://127.0.0.1/"},"steps":[` + steps + `]}`)); err == nil {
			t.Fatal("accepted 17 steps")
		}
	})
}

func TestBrowserWaitCancellation(t *testing.T) {
	duration := 30000
	for _, test := range []struct {
		name   string
		cancel bool
		want   error
	}{
		{"deadline", false, context.DeadlineExceeded}, {"caller cancellation", true, context.Canceled},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
			defer cancel()
			if test.cancel {
				timer := time.AfterFunc(time.Millisecond, cancel)
				defer timer.Stop()
			}
			started := time.Now()
			err := runBrowserSteps(ctx, []Step{{Action: "wait", DurationMS: &duration}}, nil)
			if !errors.Is(err, test.want) || time.Since(started) > time.Second {
				t.Fatalf("err=%v elapsed=%s", err, time.Since(started))
			}
		})
	}
}

func TestBrowserWaitOptionalContentAndExport(t *testing.T) {
	browser := diagnosticWarmBrowser(t)
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/card" && r.URL.Path != "/empty" {
			w.WriteHeader(404)
			return
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("X-Fixture", "optional")
		_, _ = io.WriteString(w, `<main>General</main>`)
		if r.URL.Path == "/card" {
			_, _ = io.WriteString(w, `<script>addEventListener('DOMContentLoaded',()=>setTimeout(()=>{const section=document.createElement('section');section.textContent='Late review';document.body.append(section)},100))</script>`)
		}
	}))
	defer target.Close()
	for _, path := range []string{"/card", "/empty"} {
		t.Run(path, func(t *testing.T) {
			cases := diagnosticCases(t, fmt.Sprintf(`{"step_sets":{"settle":[{"action":"wait_for","selector":"main"},{"action":"wait","duration_ms":500}]},"cases":[{"name":"settled","transport":"browser","step_set":"settle","operation":{"mode":"browser","wait_until":"domcontentloaded","timeout_ms":5000,"request":{"url":%q}},"check":{"status":200,"contains":%q}}]}`, target.URL+path, map[string]string{"/card": "Late review", "/empty": "General"}[path]), proxyRoutes{})
			run := diagnosticTestRun(t, proxyRoutes{})
			run.browser = browser
			report := run.execute(t.Context(), cases)
			if len(report.Cases) != 1 || report.Cases[0].CheckStatus != "pass" {
				t.Fatalf("report=%+v", report)
			}
			file := filepath.Join(t.TempDir(), "operation.json")
			if err := exportDiagnostic(cases, report, "settled", file); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			operation, err := decodeOperation(strings.NewReader(string(data)))
			if err != nil || len(operation.Steps) != 2 {
				t.Fatalf("operation=%s err=%v", data, err)
			}
			if step := operation.Steps[1]; step.Action != "wait" || step.DurationMS == nil || *step.DurationMS != 500 {
				t.Fatalf("step=%+v", step)
			}
			response := postOperation(t, &FetchHandler{Browser: browser}, string(data))
			if response.Code != 200 {
				t.Fatalf("api=%d body=%s", response.Code, response.Body)
			}
			result := decodeResult(t, response)
			if result.Status != 200 || result.Headers.Get("X-Fixture") != "optional" || strings.Contains(result.Body, ">Late review</section>") != (path == "/card") {
				t.Fatalf("result=%+v", result)
			}
		})
	}
	if calls.Load() != 4 {
		t.Fatalf("navigations=%d", calls.Load())
	}
}

func TestBrowserWaitBudgetNeverReplays(t *testing.T) {
	browser := diagnosticWarmBrowser(t)
	var calls, actions atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/start":
			calls.Add(1)
			_, _ = io.WriteString(w, `<button id="go" onclick="fetch('/action',{method:'POST'})">Go</button>`)
		case "/action":
			actions.Add(1)
			_, _ = io.WriteString(w, "ack")
		default:
			w.WriteHeader(404)
		}
	}))
	defer target.Close()
	response := postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","wait_until":"domcontentloaded","request":{"url":%q},"attempt_timeout_ms":500,"overall_timeout_ms":2000,"retry_policy":{"attempts":3,"backoff_ms":1,"errors":["timeout","transport"]},"steps":[{"action":"click","selector":"#go","wait_for_response":{"method":"POST","url":%q,"save_as":"ack"}},{"action":"wait","duration_ms":30000},{"action":"click","selector":"#go"}]}`, target.URL+"/start", target.URL+"/action"))
	if response.Code != 504 || calls.Load() != 1 || actions.Load() != 1 || !strings.Contains(response.Body.String(), "step 2 (wait)") {
		t.Fatalf("api=%d navigations=%d actions=%d body=%s", response.Code, calls.Load(), actions.Load(), response.Body)
	}
}

func TestBrowserWaitRefusalSkipsSteps(t *testing.T) {
	browser := diagnosticWarmBrowser(t)
	for _, test := range []struct {
		name      string
		status    int
		challenge bool
	}{
		{"unauthorized", 401, false}, {"forbidden", 403, false}, {"mitigated", 200, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				if test.challenge {
					w.Header().Set("Cf-Mitigated", "challenge")
				}
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, "Refused")
			}))
			defer target.Close()
			response := postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","request":{"url":%q},"timeout_ms":2000,"steps":[{"action":"wait","duration_ms":30000}]}`, target.URL))
			if response.Code != 200 {
				t.Fatalf("api=%d body=%s", response.Code, response.Body)
			}
			if result := decodeResult(t, response); result.Status != test.status || !strings.Contains(result.Body, "Refused") {
				t.Fatalf("result=%+v", result)
			}
		})
	}
}
