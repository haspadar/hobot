package hobot

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/network"
)

func TestBrowserBase64Bytes(t *testing.T) {
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	for _, file := range []string{"pixel.png", "invalid-utf8.bin"} {
		data, err := os.ReadFile("testdata/browser-bytes/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, compressed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/gzip=%v", file, compressed), func(t *testing.T) {
				var calls atomic.Int32
				donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/favicon.ico" {
						w.WriteHeader(204)
						return
					}
					calls.Add(1)
					if r.Method != "GET" {
						t.Errorf("method=%s", r.Method)
					}
					w.Header().Set("Content-Type", "text/plain")
					if file == "pixel.png" {
						w.Header().Set("Content-Type", "image/png")
					}
					w.Header().Set("X-Fixture", file)
					if compressed {
						w.Header().Set("Content-Encoding", "gzip")
						writer := gzip.NewWriter(w)
						_, _ = writer.Write(data)
						_ = writer.Close()
					} else {
						_, _ = w.Write(data)
					}
				}))
				defer donor.Close()
				result := decodeResult(t, postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q}}`, donor.URL)))
				decoded, err := base64.StdEncoding.DecodeString(result.Body)
				if err != nil || !bytes.Equal(decoded, data) || result.BodyEncoding != "base64" || result.Status != 200 || result.Headers.Get("X-Fixture") != file || calls.Load() != 1 {
					t.Fatalf("result=%+v bytes=%x error=%v calls=%d", result, decoded, err, calls.Load())
				}
			})
		}
	}
}

func TestBrowserBase64BoundariesAndFailures(t *testing.T) {
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	const limit = 37
	browser.Base64Limit = limit
	// Warm up outside the short timeout checks.
	warm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("warm")) }))
	defer warm.Close()
	decodeResult(t, postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q}}`, warm.URL)))
	for _, tc := range []struct {
		name                          string
		status                        int
		size                          int
		challenge, chunked, cut, hang bool
		code                          int
	}{
		{name: "zero bytes", status: 200, code: 200},
		{name: "empty", status: 204, code: 200},
		{name: "reset", status: 205, code: 200},
		{name: "limit", status: 200, size: limit, code: 200},
		{name: "over limit", status: 200, size: limit + 1, code: 502},
		{name: "chunked limit", status: 200, size: limit, chunked: true, code: 200},
		{name: "chunked over limit", status: 200, size: limit + 1, chunked: true, code: 502},
		{name: "unauthorized", status: 401, size: 10, code: 200},
		{name: "forbidden", status: 403, size: 10, code: 200},
		{name: "rate limited", status: 429, size: 10, code: 200},
		{name: "unavailable", status: 503, size: 10, code: 200},
		{name: "challenge", status: 200, size: 10, challenge: true, code: 200},
		{name: "truncated", status: 200, size: 10, cut: true, code: 502},
		{name: "timeout", status: 200, hang: true, code: 504},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/favicon.ico" {
					w.WriteHeader(204)
					return
				}
				calls.Add(1)
				w.Header().Set("Content-Type", "text/plain")
				if tc.challenge {
					w.Header().Set("Cf-Mitigated", "challenge")
				}
				if tc.cut {
					w.Header().Set("Content-Length", "100")
				}
				w.WriteHeader(tc.status)
				if tc.chunked || tc.hang {
					if err := http.NewResponseController(w).Flush(); err != nil {
						t.Error(err)
						return
					}
				}
				if tc.hang {
					<-r.Context().Done()
					return
				}
				_, _ = w.Write(bytes.Repeat([]byte(" "), tc.size))
			}))
			defer donor.Close()
			timeout := 30000
			if tc.hang {
				// Allow the tab to initialize before the upstream stalls.
				timeout = 3000
			}
			response := postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":%d,"request":{"url":%q}}`, timeout, donor.URL))
			if response.Code != tc.code || calls.Load() != 1 {
				t.Fatalf("HTTP=%d calls=%d body=%s", response.Code, calls.Load(), response.Body)
			}
			if tc.code != 200 {
				if strings.Contains(response.Body.String(), `"body"`) {
					t.Fatalf("partial body: %s", response.Body)
				}
				return
			}
			result := decodeResult(t, response)
			if result.Status != tc.status {
				t.Fatalf("status=%d", result.Status)
			}
			if tc.status >= 300 || tc.challenge {
				if result.Body != "" || result.BodyEncoding != "" {
					t.Fatalf("refusal leaked: %+v", result)
				}
			} else {
				decoded, err := base64.StdEncoding.DecodeString(result.Body)
				if err != nil || len(decoded) != tc.size || result.BodyEncoding != "base64" {
					t.Fatalf("bytes=%d encoding=%s error=%v", len(decoded), result.BodyEncoding, err)
				}
			}
		})
	}
}

func TestBrowserBase64RedirectAndNoRendering(t *testing.T) {
	var calls atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(204)
			return
		}
		calls.Add(1)
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/body", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<script>fetch('/unexpected')</script>`))
	}))
	defer donor.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	result := decodeResult(t, postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q}}`, donor.URL+"/start")))
	decoded, err := base64.StdEncoding.DecodeString(result.Body)
	if err != nil || string(decoded) != `<script>fetch('/unexpected')</script>` || calls.Load() != 2 {
		t.Fatalf("body=%s error=%v calls=%d", decoded, err, calls.Load())
	}
}

func TestBrowserBase64Cancellation(t *testing.T) {
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	started := make(chan struct{})
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(200)
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
			return
		}
		close(started)
		<-r.Context().Done()
	}))
	defer donor.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := browser.Fetch(ctx, Operation{BodyEncoding: "base64", Requests: []Request{{URL: donor.URL}}})
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("fetch ended before request: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("cancelled download succeeded")
	}
}

func TestBrowserBase64Validation(t *testing.T) {
	for _, extra := range []string{
		`,"steps":[{"action":"wait","duration_ms":1}]`,
		`,"result":{"type":"html"}`,
		`,"results":{"page":{"type":"html"}}`,
		`,"wait_until":"load"`,
		`,"retry_policy":{"max_attempts":2,"backoff_ms":1}`,
		`,"retry":false`,
	} {
		t.Run(extra, func(t *testing.T) {
			response := postOperation(t, &FetchHandler{}, `{"mode":"browser","body_encoding":"base64","request":{"url":"http://127.0.0.1/"}`+extra+`}`)
			if response.Code != 400 {
				t.Fatalf("HTTP=%d body=%s", response.Code, response.Body)
			}
		})
	}
}

func TestBrowserBase64Headers(t *testing.T) {
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(204)
			return
		}
		if r.Header.Get("User-Agent") != "Fixture/1" || r.Header.Get("Accept-Language") != "de" {
			t.Errorf("headers=%v", r.Header)
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer donor.Close()
	decodeResult(t, postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q,"headers":{"User-Agent":"Fixture/1","Accept-Language":"de","Accept":"image/png"}}}`, donor.URL)))
}

func TestBrowserBase64StopsChallengeRedirect(t *testing.T) {
	var calls atomic.Int32
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(204)
			return
		}
		calls.Add(1)
		w.Header().Set("Cf-Mitigated", "challenge")
		http.Redirect(w, r, "/unexpected", http.StatusFound)
	}))
	defer donor.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	result := decodeResult(t, postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q}}`, donor.URL)))
	if result.Status != 302 || result.Body != "" || result.BodyEncoding != "" || calls.Load() != 1 {
		t.Fatalf("result=%+v calls=%d", result, calls.Load())
	}
}

func TestBrowserBase64UnavailableResponse(t *testing.T) {
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="sample.bin"`)
		_, _ = w.Write([]byte{0xff, 0x00})
	}))
	defer donor.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	response := postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q}}`, donor.URL))
	if response.Code != 502 || strings.Contains(response.Body.String(), `"body"`) {
		t.Fatalf("HTTP=%d body=%s", response.Code, response.Body)
	}
}

func TestBrowserBase64TruncatedGzip(t *testing.T) {
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	_, _ = writer.Write([]byte("complete data"))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", fmt.Sprint(compressed.Len()+10))
		_, _ = w.Write(compressed.Bytes())
	}))
	defer donor.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	response := postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q}}`, donor.URL))
	if response.Code != 502 || strings.Contains(response.Body.String(), `"body"`) {
		t.Fatalf("HTTP=%d body=%s", response.Code, response.Body)
	}
}

func TestBrowserBase64AboveLegacyLimit(t *testing.T) {
	body := bytes.Repeat([]byte(" "), 7368333)
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(204)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=iso-8859-1")
		_, _ = w.Write(body)
	}))
	defer donor.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	if browser.base64Limit() != 104857600 {
		t.Fatalf("default=%d", browser.base64Limit())
	}
	result := decodeResult(t, postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q}}`, donor.URL)))
	decoded, err := base64.StdEncoding.Strict().DecodeString(result.Body)
	if err != nil || !bytes.Equal(decoded, body) {
		t.Fatalf("bytes=%d error=%v", len(decoded), err)
	}
}

func TestBrowserBase64Configuration(t *testing.T) {
	path := configFile(t, `{"serve":{"browser_base64_limit":8192}}`)
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"default", nil, 104857600},
		{"file", []string{"--config", path}, 8192},
		{"flag", []string{"--config", path, "--browser-base64-limit=37"}, 37},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config, err := parsedServeConfig(t, tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			if config.Serve.BrowserBase64Limit != tc.want || config.proxyConfig().browserBase64Limit != tc.want {
				t.Fatalf("config=%+v", config.Serve)
			}
		})
	}
	for _, value := range []string{"0", "-1", "abc", "9223372036854775807", "9223372036854775808"} {
		t.Run(value, func(t *testing.T) {
			if _, err := parsedServeConfig(t, "--browser-base64-limit", value); err == nil {
				t.Fatal("invalid limit accepted")
			}
		})
	}
	for _, value := range []string{"0", "-1", "9223372036854775807"} {
		if _, err := parsedServeConfig(t, "--config", configFile(t, `{"serve":{"browser_base64_limit":`+value+`}}`)); err == nil {
			t.Fatalf("invalid file value %s accepted", value)
		}
	}
}

func TestDiagnosticPlanRejectsBrowserBase64(t *testing.T) {
	plan, err := readDiagnosticPlan(strings.NewReader(`{"cases":[{"name":"bytes","transport":"browser","operation":{"mode":"browser","body_encoding":"base64","request":{"url":"http://127.0.0.1/"}},"check":{"status":200}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.prepare(proxyRoutes{}); err == nil || !strings.Contains(err.Error(), "browser base64") {
		t.Fatalf("error=%v", err)
	}
}

func TestBrowserBase64ProxyRoute(t *testing.T) {
	var calls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bytes" {
			w.WriteHeader(204)
			return
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte{0xff, 0x80})
	}))
	defer proxy.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	browser.Base64Limit = 3
	defer browser.Close()
	result := decodeResult(t, postOperation(t, &FetchHandler{
		proxies:        map[string]Fetcher{"fixture": browser},
		browserProxies: map[string]Fetcher{"fixture": browserProxyFetcher{browser: browser, proxy: proxy.URL}},
	}, `{"mode":"browser","proxy":"fixture","body_encoding":"base64","timeout_ms":30000,"request":{"url":"http://source.invalid/bytes"}}`))
	if result.Status != 200 || result.Body != "/4A=" || calls.Load() != 1 {
		t.Fatalf("result=%+v calls=%d", result, calls.Load())
	}
}

func TestBrowserBase64KeepsOnlyInitialMainChain(t *testing.T) {
	var foreign atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { foreign.Add(1); _, _ = w.Write([]byte("foreign")) }))
	defer other.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	for _, html := range []string{
		`<p>Header refresh</p>`,
		`<iframe src="/child"></iframe><img src="/image"><img src="/">`,
		`<meta http-equiv="refresh" content="0;url=/replace"><p>Original</p>`,
		`<iframe src="` + other.URL + `/child"></iframe><img src="` + other.URL + `/image">`,
	} {
		t.Run(html, func(t *testing.T) {
			var refresh string
			if html == "<p>Header refresh</p>" {
				refresh = "0; url=/header-refresh"
			}
			var main, extra atomic.Int32
			donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/favicon.ico" {
					w.WriteHeader(204)
					return
				}
				if r.URL.Path != "/" {
					extra.Add(1)
					_, _ = w.Write([]byte("replacement"))
					return
				}
				main.Add(1)
				w.Header().Set("Content-Type", "text/html")
				w.Header().Set("X-Fixture", "original")
				if refresh != "" {
					w.Header().Set("Refresh", refresh)
				}
				_, _ = w.Write([]byte(html))
			}))
			defer donor.Close()
			response := postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q}}`, donor.URL))
			result := decodeResult(t, response)
			decoded, err := base64.StdEncoding.DecodeString(result.Body)
			if err != nil || string(decoded) != html || result.Headers.Get("X-Fixture") != "original" || result.Headers.Get("Refresh") != refresh || result.Headers.Get("Content-Security-Policy") != "" || main.Load() != 1 || extra.Load() != 0 || foreign.Load() != 0 {
				t.Fatalf("body=%s error=%v main=%d extra=%d foreign=%d", decoded, err, main.Load(), extra.Load(), foreign.Load())
			}
		})
	}
}

func TestBrowserBase64RequestFloodDoesNotHangOrSendResources(t *testing.T) {
	var main, extra atomic.Int32
	var html strings.Builder
	html.WriteString("<!doctype html>")
	for i := range 4000 {
		fmt.Fprintf(&html, `<img src="/extra?n=%d">`, i)
	}
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(204)
			return
		}
		if r.URL.Path != "/" {
			extra.Add(1)
			return
		}
		main.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(html.String()))
	}))
	defer donor.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	response := postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":10000,"request":{"url":%q}}`, donor.URL))
	if response.Code == 200 {
		result := decodeResult(t, response)
		decoded, err := base64.StdEncoding.DecodeString(result.Body)
		if err != nil || string(decoded) != html.String() {
			t.Fatalf("bytes=%d error=%v", len(decoded), err)
		}
	} else if response.Code != 502 || !strings.Contains(response.Body.String(), errBrowserByteEventsFull.Error()) {
		t.Fatalf("HTTP=%d body=%s", response.Code, response.Body)
	}
	t.Logf("Результат потока событий: HTTP %d", response.Code)
	if main.Load() != 1 || extra.Load() != 0 {
		t.Fatalf("main=%d extra=%d", main.Load(), extra.Load())
	}
}

func TestBrowserByteEventSinkCancelsWithoutBlocking(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(context.Canceled)
	sink := browserByteEventSink(make(chan any, 1), cancel)
	sink(&network.EventLoadingFinished{})
	returned := make(chan struct{})
	go func() { sink(&network.EventLoadingFinished{}); close(returned) }()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-returned:
	case <-timer.C:
		t.Fatal("full event queue blocked the CDP listener")
	}
	if !errors.Is(context.Cause(ctx), errBrowserByteEventsFull) {
		t.Fatalf("cause=%v", context.Cause(ctx))
	}
}

func TestBrowserBase64FollowsCrossHostRedirect(t *testing.T) {
	var first, final atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(204)
			return
		}
		final.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte{0xff})
	}))
	defer target.Close()
	donor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(204)
			return
		}
		first.Add(1)
		http.Redirect(w, r, strings.Replace(target.URL, "127.0.0.1", "localhost", 1), http.StatusFound)
	}))
	defer donor.Close()
	browser := NewBrowserFetcher(browserExecutable(t), false)
	defer browser.Close()
	result := decodeResult(t, postOperation(t, &FetchHandler{Browser: browser}, fmt.Sprintf(`{"mode":"browser","body_encoding":"base64","timeout_ms":30000,"request":{"url":%q}}`, donor.URL)))
	if result.Status != 200 || result.Body != "/w==" || first.Load() != 1 || final.Load() != 1 {
		t.Fatalf("result=%+v first=%d final=%d", result, first.Load(), final.Load())
	}
}
