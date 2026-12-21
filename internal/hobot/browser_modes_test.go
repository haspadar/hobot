package hobot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type modeRecordingFetcher struct {
	mode   string
	called bool
}

func (f *modeRecordingFetcher) Fetch(_ context.Context, o Operation) (Result, error) {
	f.mode, f.called = o.BrowserMode, true
	return Result{Status: 200, Body: "mode"}, nil
}

func TestFetchBrowserModeContract(t *testing.T) {
	for _, tc := range []struct {
		mode, field string
		status      int
	}{
		{"browser", ``, 200},
		{"browser", `,"browser_mode":""`, 400},
		{"browser", `,"browser_mode":null`, 400},
		{"browser", `,"browser_mode":"headless"`, 200},
		{"browser", `,"browser_mode":"headed"`, 200},
		{"browser", `,"browser_mode":"auto"`, 400},
		{"plain", `,"browser_mode":"headless"`, 400},
		{"plain", `,"browser_mode":"headed"`, 400},
		{"browser", `,"browser_mode":1`, 400},
	} {
		t.Run(tc.mode+tc.field, func(t *testing.T) {
			recorder := &modeRecordingFetcher{}
			handler := &FetchHandler{Browser: recorder, Plain: recorder}
			body := `{"mode":"` + tc.mode + `","request":{"url":"https://example.test/"}` + tc.field + `}`
			request := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("status %d: %s", response.Code, response.Body.String())
			}
			if recorder.called != (tc.status == 200) {
				t.Fatal("invalid dispatch")
			}
			if tc.status == 200 {
				var input Operation
				if err := json.Unmarshal([]byte(body), &input); err != nil {
					t.Fatal(err)
				}
				if recorder.mode != input.BrowserMode {
					t.Fatal("browser mode lost at endpoint")
				}
			}
		})
	}
}

func TestBrowserModeSurvivesPreparedWireRoundTrip(t *testing.T) {
	for _, mode := range []string{"", "headless", "headed"} {
		t.Run(mode, func(t *testing.T) {
			input := Operation{Mode: "browser", BrowserMode: mode, Request: &Request{URL: "https://example.test/"}}
			prepared, err := prepareOperation(input)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(prepared.operation)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := decodeOperation(strings.NewReader(string(encoded)))
			if err != nil {
				t.Fatal(err)
			}
			if decoded.BrowserMode != mode {
				t.Fatalf("mode lost: %s", encoded)
			}
		})
	}
}

func TestBrowserModesShareBudgetAndClose(t *testing.T) {
	modes := newBrowserModes(true, 1, 123)
	defer modes.Close()
	legacy, err := modes.pool(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	headless, err := modes.pool(context.Background(), "headless")
	if err != nil {
		t.Fatal(err)
	}
	if legacy == headless || legacy.slot != headless.slot || headless.Base64Limit != 123 {
		t.Fatal("mode pools are not isolated with a shared budget")
	}
	modes.slots <- struct{}{}
	_, err = modes.fetch(context.Background(), Operation{BrowserMode: "headless"}, "http://proxy.test")
	<-modes.slots
	if err != errBrowserBusy {
		t.Fatalf("shared budget: %v", err)
	}
	modes.Close()
	if _, err := modes.pool(context.Background(), ""); err == nil {
		t.Fatal("closed pool accepted operation")
	}
}

func TestFetchBrowserModeProxyDispatch(t *testing.T) {
	recorder := &modeRecordingFetcher{}
	handler := &FetchHandler{proxies: map[string]Fetcher{"edge": recorder}, browserProxies: map[string]Fetcher{"edge": recorder}}
	request := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(`{"mode":"browser","browser_mode":"headed","proxy":"edge","request":{"url":"https://example.test/"}}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 200 || recorder.mode != "headed" {
		t.Fatalf("proxy dispatch: %d mode %q", response.Code, recorder.mode)
	}
}

func TestBrowserModesConcurrentClose(t *testing.T) {
	modes := newBrowserModes(false, 1, 0)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			_, _ = modes.pool(context.Background(), "headless")
		}
	}()
	modes.Close()
	<-done
	modes.Close()
}

func TestBrowserModesSlowDisplay(t *testing.T) {
	modes := newBrowserModes(false, 1, 0)
	defer modes.Close()
	started := make(chan struct{})
	modes.startDisplay = func(ctx context.Context) ([]string, func(), error) {
		close(started)
		<-ctx.Done()
		return nil, nil, ctx.Err()
	}
	startup, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); _, _ = modes.pool(startup, "headed") }()
	<-started
	ctx, stop := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer stop()
	if _, err := modes.pool(ctx, "headless"); err != nil {
		t.Errorf("blocked headless: %v", err)
	}
	if _, err := modes.pool(ctx, "headed"); err != context.DeadlineExceeded {
		t.Errorf("waiting headed: %v", err)
	}
	modes.Close()
	<-done
	if startup.Err() != nil {
		t.Fatal("display startup blocked independent requests")
	}
}
