package hobot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestDiagnosticTransportAllowsRequestAfterRefusal(t *testing.T) {
	for _, refusal := range []struct {
		name   string
		status int
		header string
		body   string
	}{
		{"unauthorized", 401, "", "sign in"},
		{"forbidden", 403, "", "access denied"},
		{"challenge header", 200, "challenge", "verification required"},
		{"challenge body", 200, "", "<script>window._cf_chl_opt={}</script>"},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			var permitted atomic.Int32
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/notice" {
					w.Header().Set("Cf-Mitigated", refusal.header)
					w.WriteHeader(refusal.status)
					_, _ = io.WriteString(w, refusal.body)
					return
				}
				permitted.Add(1)
				_, _ = io.WriteString(w, "help")
			}))
			defer fixture.Close()
			trace := &diagnosticTrace{}
			client := &http.Client{Transport: diagnosticTransport{next: fixture.Client().Transport, trace: trace}}
			for _, path := range []string{"/notice", "/help"} {
				request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fixture.URL+path, nil)
				if err != nil {
					t.Fatal(err)
				}
				response, err := client.Do(request)
				if err != nil {
					t.Fatal(err)
				}
				_, readErr := io.Copy(io.Discard, response.Body)
				closeErr := response.Body.Close()
				if readErr != nil || closeErr != nil {
					t.Fatalf("body: %v %v", readErr, closeErr)
				}
			}
			if permitted.Load() != 1 || !trace.challenge("") {
				t.Fatalf("permitted=%d refused=%v", permitted.Load(), trace.challenge(""))
			}
		})
	}
}

func TestDiagnosticTransportRetainsMethodGuards(t *testing.T) {
	for _, guard := range []struct {
		name, method string
		unsafe       bool
	}{
		{"unsafe method", http.MethodDelete, false},
		{"sticky unsafe", http.MethodGet, true},
	} {
		t.Run(guard.name, func(t *testing.T) {
			var hits atomic.Int32
			fixture := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
			defer fixture.Close()
			trace := &diagnosticTrace{refused: true, unsafe: guard.unsafe}
			request, err := http.NewRequestWithContext(context.Background(), guard.method, fixture.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := (diagnosticTransport{next: fixture.Client().Transport, trace: trace}).RoundTrip(request)
			if response != nil || !errors.Is(err, errDiagnosticUnsafe) || hits.Load() != 0 {
				t.Fatalf("response=%v err=%v hits=%d", response, err, hits.Load())
			}
		})
	}
}
