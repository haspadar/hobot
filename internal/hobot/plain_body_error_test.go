package hobot

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"syscall"
	"testing"
)

func TestTruncatedRefusalAPI(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		options string
		calls   int
		api     int
	}{
		{"unauthorized", 401, "", 1, 200}, {"forbidden", 403, "", 1, 200},
		{"missing", 404, "", 1, 200}, {"rate limit", 429, "", 1, 200},
		{"server error", 500, "", 1, 200}, {"temporary", 503, "", 2, 200},
		{"base64", 403, `,"body_encoding":"base64"`, 1, 200},
		{"named", 403, `,"results":{"value":{"type":"json_value","pointer":"/x"}}`, 1, 200},
		{"retry disabled", 403, `,"retry":false`, 1, 200},
		{"policy terminal", 403, `,"retry_policy":{"attempts":3,"backoff_ms":1}`, 1, 200},
		{"policy error retry", 503, `,"retry_policy":{"attempts":2,"backoff_ms":1,"statuses":[503],"errors":["transport"]}`, 2, 200},
		{"successful status", 200, "", 2, 502},
		{"successful no retry", 206, `,"retry":false`, 1, 502},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Length", "100")
				w.Header().Set("X-Origin", "local")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte("refused"))
			}))
			defer origin.Close()
			handler := &FetchHandler{Plain: retryFetcher{next: &PlainFetcher{}}}
			response := postOperation(t, handler, fmt.Sprintf(`{"request":{"url":%q}%s}`, origin.URL, tc.options))
			var result Result
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != tc.api || int(calls.Load()) != tc.calls {
				t.Fatalf("API=%d response=%s upstream calls=%d", response.Code, response.Body, calls.Load())
			}
			if tc.api == 502 {
				if response.Body.String() != "{\"error\":\"unexpected EOF\"}\n" {
					t.Fatalf("response=%s", response.Body)
				}
				return
			}
			if result.Status != tc.status || result.Body != "" || result.BodyEncoding != "" || result.Results != nil ||
				result.BodyError == nil || result.BodyError.Code != "incomplete_body" || result.BodyError.Message != "unexpected EOF" ||
				result.Headers.Get("Content-Length") != "100" || result.Headers.Get("X-Origin") != "local" {
				t.Fatalf("response=%s", response.Body)
			}
		})
	}
}

func TestTruncatedRefusalStopsChain(t *testing.T) {
	var paths []string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/refusal" {
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(403)
		}
		_, _ = w.Write([]byte("short"))
	}))
	defer origin.Close()
	response := postOperation(t, &FetchHandler{Plain: retryFetcher{next: &PlainFetcher{}}}, fmt.Sprintf(`{"requests":[{"url":%q},{"url":%q},{"url":%q}]}`, origin.URL+"/first", origin.URL+"/refusal", origin.URL+"/never"))
	result := decodeResult(t, response)
	if response.Code != 200 || result.Status != 403 || result.BodyError == nil || len(paths) != 2 || paths[1] != "/refusal" {
		t.Fatalf("paths=%v response=%s", paths, response.Body)
	}
}

func TestCompleteRefusalHasNoBodyError(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403); _, _ = w.Write([]byte("refused")) }))
	defer origin.Close()
	response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"request":{"url":%q}}`, origin.URL))
	result := decodeResult(t, response)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	if result.Status != 403 || result.Body != "refused" || fields["body_error"] != nil {
		t.Fatalf("response=%s", response.Body)
	}
}

// A body with bytes and an error in the same Read catches partial-byte leaks.
type interruptedRefusalBody struct {
	err    error
	closed bool
}

func (b *interruptedRefusalBody) Read(p []byte) (int, error) { return copy(p, "short"), b.err }
func (b *interruptedRefusalBody) Close() error               { b.closed = true; return nil }

func TestRefusalBodyErrorClasses(t *testing.T) {
	for _, tc := range []struct {
		name       string
		err        error
		incomplete bool
	}{
		{"reset", syscall.ECONNRESET, true},
		{"unexpected EOF", io.ErrUnexpectedEOF, true},
		{"idle", errUpstreamIdleTimeout, false},
		{"deadline", context.DeadlineExceeded, false},
		{"cancel", context.Canceled, false},
		{"other", errors.New("body read failed"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := &interruptedRefusalBody{err: tc.err}
			fetcher := &PlainFetcher{doRequest: func(_ *http.Client, req *http.Request, _ bool) (*http.Response, error) {
				return &http.Response{StatusCode: 403, Header: make(http.Header), Body: body, Request: req}, nil
			}}
			result, err := fetcher.Fetch(t.Context(), Operation{Requests: []Request{{Method: "GET", URL: "http://fixture.invalid"}}})
			if !errors.Is(err, tc.err) || (result.BodyError != nil) != tc.incomplete || result.Body != "" || !body.closed {
				t.Fatalf("result=%+v err=%v closed=%v", result, err, body.closed)
			}
		})
	}
}

func TestRefusalIdleTimeoutKeepsDefaultRetry(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := calls.Add(1)
		w.WriteHeader(403)
		if attempt == 1 {
			_ = http.NewResponseController(w).Flush()
			<-r.Context().Done()
			return
		}
		_, _ = w.Write([]byte("refused"))
	}))
	defer origin.Close()
	response := postOperation(t, &FetchHandler{Plain: retryFetcher{next: &PlainFetcher{}}}, fmt.Sprintf(`{"idle_timeout_ms":50,"request":{"url":%q}}`, origin.URL))
	result := decodeResult(t, response)
	if response.Code != 200 || result.Status != 403 || result.Body != "refused" || calls.Load() != 2 || result.BodyError != nil {
		t.Fatalf("calls=%d response=%s", calls.Load(), response.Body)
	}
}

func TestOversizedInterruptedRefusalKeepsServiceError(t *testing.T) {
	var encoded bytes.Buffer
	writer := gzip.NewWriter(&encoded)
	if _, err := writer.Write([]byte("abcdef")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	// The missing gzip trailer returns the final decoded bytes and unexpected EOF together.
	truncated := encoded.Bytes()[:encoded.Len()-8]
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", fmt.Sprint(len(truncated)))
		w.WriteHeader(403)
		_, _ = w.Write(truncated)
	}))
	defer origin.Close()
	response := postOperation(t, &FetchHandler{Plain: &PlainFetcher{Base64Limit: 5}}, fmt.Sprintf(`{"retry":false,"body_encoding":"base64","request":{"url":%q}}`, origin.URL))
	if response.Code != 502 || response.Body.String() != "{\"error\":\"unexpected EOF\"}\n" {
		t.Fatalf("API=%d response=%s", response.Code, response.Body)
	}
}
