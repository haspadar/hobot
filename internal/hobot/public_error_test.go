package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestPublicFetchErrorKeepsReasonsAndTypes(t *testing.T) {
	dns := &net.DNSError{Name: "private-marker", Server: "private-marker", Err: "private-marker"}
	for _, tc := range []struct {
		name  string
		cause error
		want  string
	}{
		{"deadline", context.DeadlineExceeded, "operation deadline exceeded"},
		{"idle", errUpstreamIdleTimeout, "upstream idle timeout"},
		{"proxy capacity", errNoFreeProxy, "no free compatible proxy"},
		{"discovery nonmatch", errNoDiscoveredProxy, "discovery found no working proxy"},
		{"discovery capacity", errDiscoveryCacheBusy, "fetch discovery concurrency limit reached"},
		{"reset", syscall.ECONNRESET, "connection reset"},
		{"refused", syscall.ECONNREFUSED, "connection refused"},
		{"dns", dns, "upstream DNS lookup failed"},
		{"arbitrary", errors.New("private-marker"), "upstream request failed"},
		{"size", errors.New("response exceeds 37 bytes"), "response exceeds 37 bytes"},
		{"size injection", errors.New("response exceeds 37 bytes private-marker"), "upstream request failed"},
		{"redirect", errors.New("too many redirects"), "too many redirects"},
		{"json", errors.New("source is not valid JSON"), "source is not valid JSON"},
		{"browser", &chromedp.LoadError{ErrorText: "net::ERR_CONNECTION_REFUSED"}, "browser navigation failed: net::ERR_CONNECTION_REFUSED"},
		{"browser arbitrary", &chromedp.LoadError{ErrorText: "private-marker"}, "browser navigation failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := &url.Error{Op: "Get", URL: "https://user:private-marker@example.invalid/private-marker?x=private-marker", Err: fmt.Errorf("private-marker: %w", tc.cause)}
			safe := safeFetchError(original)
			if safe.Error() != tc.want || !errors.Is(safe, tc.cause) {
				t.Fatalf("safe=%v cause=%v", safe, tc.cause)
			}
			var preserved *url.Error
			if !errors.As(safe, &preserved) || preserved != original {
				t.Fatal("URL error type lost")
			}
		})
	}
}

func TestPublicSolverFailuresOmitRemoteText(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{503, "private-marker", "solver answered HTTP 503"},
		{200, `{"status":"error","message":"private-marker"}`, "solver failed to obtain clearance"},
		{200, `{"status":"ok","solution":{"userAgent":"private-marker"}}`, "solver returned an incomplete pass"},
		{200, `{"status":"private-marker","bad":!}`, "solver returned invalid JSON"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			_, err := newFlareSolverr(server.URL, time.Second).Solve(t.Context(), "https://example.invalid/?password=private-marker", nil)
			safe := safeFetchError(err)
			if safe == nil || safe.Error() != tc.want {
				t.Fatalf("error=%v", safe)
			}
			var solver *solverError
			if !errors.As(safe, &solver) {
				t.Fatal("solver error type lost")
			}
			if strings.Contains(tc.body, `"bad"`) {
				var syntax *json.SyntaxError
				if !errors.As(safe, &syntax) {
					t.Fatal("JSON syntax error type lost")
				}
			}
		})
	}
}

func TestPublicHTTPFailuresOmitTransportText(t *testing.T) {
	h := &FetchHandler{Plain: failedFetcher{err: fmt.Errorf("private-marker: %w", syscall.ECONNREFUSED)}}
	r := postOperation(t, h, `{"request":{"url":"http://example.invalid/?secret=private-marker"}}`)
	if r.Code != 502 || strings.Contains(r.Body.String(), "private-marker") || !strings.Contains(r.Body.String(), "connection refused") {
		t.Fatalf("HTTP=%d body=%s", r.Code, r.Body)
	}
}

func TestTransportFetchErrorsHideQuery(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer upstream.Close()
	target := upstream.URL + "/?arg=private-marker"
	r := postOperation(t, &FetchHandler{Plain: &PlainFetcher{}}, fmt.Sprintf(`{"request":{"url":%q},"timeout_ms":30}`, target))
	if r.Code != 504 || strings.Contains(r.Body.String(), "private-marker") {
		t.Fatalf("HTTP=%d body=%s", r.Code, r.Body)
	}
	var out bytes.Buffer
	if err := fetchCommand([]string{"--timeout-ms=30", target}, &out); err == nil || strings.Contains(err.Error(), "private-marker") {
		t.Fatalf("error=%v", err)
	}
}

func TestFetchFailureContext(t *testing.T) {
	cause := &url.Error{Op: "Get", URL: "https://example.invalid/?secret=hidden", Err: context.DeadlineExceeded}
	for _, tc := range []struct {
		label string
		err   error
		want  string
	}{
		{"step", &operationError{"step 2 (wait)", cause}, "step 2 (wait): operation deadline exceeded"},
		{"identifier", resultError("phone", cause), `result "phone": operation deadline exceeded`},
		{"URL", resultError(cause.URL, cause), "operation deadline exceeded"},
		{"buffer", errBrowserByteEventsFull, errBrowserByteEventsFull.Error()},
	} {
		t.Run(tc.label, func(t *testing.T) {
			got := safeFetchError(tc.err)
			if got.Error() != tc.want || !errors.Is(got, tc.err) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
