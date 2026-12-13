package hobot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const retryAfter5xxJSON = `"retry_policy":{"attempts":2,"backoff_ms":20,"max_backoff_ms":20,"retry_after_5xx":true}`

func TestRetryAfter5xxValidation(t *testing.T) {
	for _, value := range []string{`null`, `"true"`, `1`, `[]`, `{}`, `true,"RETRY_AFTER_5XX":false`} {
		_, err := decodeOperation(strings.NewReader(`{"request":{"url":"http://fixture.invalid"},"retry_policy":{"attempts":2,"backoff_ms":1,"retry_after_5xx":` + value + `}}`))
		if err == nil {
			t.Fatalf("accepted invalid boolean: %s", value)
		}
	}
	for _, fields := range []string{
		`"mode":"browser","request":{"url":"http://fixture.invalid"}`,
		`"request":{"method":"POST","url":"http://fixture.invalid"}`,
		`"request":{"method":"PUT","url":"http://fixture.invalid"}`,
		`"request":{"url":"http://fixture.invalid","body":"query"}`,
		`"request":{"url":"http://fixture.invalid","cloudflare":true}`,
		`"requests":[{"url":"http://fixture.invalid"},{"url":"http://fixture.invalid"}]`,
	} {
		_, err := decodeOperation(strings.NewReader(`{` + fields + `,` + retryAfter5xxJSON + `}`))
		if err == nil {
			t.Fatalf("accepted unsafe operation: %s", fields)
		}
	}
	_, err := decodeOperation(strings.NewReader(`{"request":{"method":"POST","url":"http://fixture.invalid"},"retry_policy":{"attempts":2,"backoff_ms":1,"read_only_post":true,"retry_after_5xx":true}}`))
	if err == nil {
		t.Fatal("accepted read-only POST with safe-read option")
	}
	for _, fields := range []string{``, `,"retry_after_5xx":false`, `,"retry_after_5xx":true`} {
		o, err := decodeOperation(strings.NewReader(`{"request":{"url":"http://fixture.invalid"},"retry_policy":{"attempts":2,"backoff_ms":1` + fields + `}}`))
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(o.RetryPolicy)
		if err != nil {
			t.Fatal(err)
		}
		var policy RetryPolicy
		if err := json.Unmarshal(data, &policy); err != nil {
			t.Fatal(err)
		}
		if policy.RetryAfter5xx != strings.Contains(fields, "true") {
			t.Fatalf("boolean changed during serialization: %s", data)
		}
	}
}

func TestRetryAfter5xxLocalRecovery(t *testing.T) {
	for _, test := range []struct {
		method, after string
		redirect      bool
		status        int
	}{
		{"GET", "1", false, 503}, {"HEAD", "0", false, 503},
		{"GET", "1", true, 503}, {"HEAD", "0", true, 503},
		{"GET", "date", false, 503},
		{"GET", "0", false, 500}, {"GET", "0", false, 599},
	} {
		t.Run(fmt.Sprintf("%s/%s/redirect=%v/status=%d", test.method, test.after, test.redirect, test.status), func(t *testing.T) {
			var mu sync.Mutex
			var arrivals []time.Time
			var earliest time.Time
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				arrivals = append(arrivals, time.Now())
				if r.Method != test.method || r.URL.RequestURI() != "/catalog?city=all" {
					t.Errorf("request changed: %s %s", r.Method, r.URL)
				}
				if len(arrivals) == 1 {
					after := test.after
					earliest = time.Now().Add(20 * time.Millisecond)
					if after == "1" {
						earliest = time.Now().Add(time.Second)
					}
					if after == "date" {
						earliest = time.Now().UTC().Add(1500 * time.Millisecond).Truncate(time.Second)
						after = earliest.Format(http.TimeFormat)
					}
					w.Header().Set("Retry-After", after)
					w.WriteHeader(test.status)
					return
				}
				_, _ = io.WriteString(w, "catalog")
			}))
			defer target.Close()
			var starts atomic.Int32
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				starts.Add(1)
				if r.URL.RequestURI() != "/start?cursor=pear" {
					t.Errorf("original URL changed: %s", r.URL)
				}
				http.Redirect(w, r, strings.Replace(target.URL, "127.0.0.1", "localhost", 1)+"/catalog?city=all", http.StatusFound)
			}))
			defer source.Close()
			rawURL, fields := target.URL+"/catalog?city=all", retryAfter5xxJSON
			if test.status != 503 {
				fields = strings.Replace(fields, `"retry_after_5xx":true`, fmt.Sprintf(`"retry_after_5xx":true,"statuses":[%d]`, test.status), 1)
			}
			if test.redirect {
				rawURL = source.URL + "/start?cursor=pear"
				fields = strings.Replace(fields, `"retry_after_5xx":true`, `"retry_after_5xx":true,"redirect_hosts":["127.0.0.1","localhost"]`, 1)
			}
			policy := &hostPolicy{hosts: make(map[string]*hostState), concurrency: 1}
			response := postOperation(t, redirectHandler(policy, nil), fmt.Sprintf(`{"request":{"url":%q,"method":%q},%s,"attempt_timeout_ms":500,"overall_timeout_ms":5000}`, rawURL, test.method, fields))
			result := decodeResult(t, response)
			mu.Lock()
			defer mu.Unlock()
			if len(arrivals) != 2 || result.Status != 200 {
				t.Fatalf("calls=%d result=%+v", len(arrivals), result)
			}
			if arrivals[1].Before(earliest) {
				t.Fatalf("retry at %v before required %v", arrivals[1], earliest)
			}
			if test.redirect && starts.Load() != 2 {
				t.Fatalf("original chain was not replayed: %d", starts.Load())
			}
			assertNoHostLeases(t, policy)
		})
	}
}

func TestRetryAfter5xxLocalTerminal(t *testing.T) {
	for _, test := range []struct {
		name   string
		values []string
		extra  string
		status int
		calls  int32
	}{
		{"malformed", []string{"soon"}, "", 503, 1},
		{"empty", []string{""}, "", 503, 1},
		{"duplicate", []string{"0", "1"}, "", 503, 1},
		{"combined", []string{"0, 1"}, "", 503, 1},
		{"negative", []string{"-1"}, "", 503, 1},
		{"over limit", []string{"31"}, "", 503, 1},
		{"overflow", []string{"999999999999999999999999"}, "", 503, 1},
		{"date over limit", []string{time.Now().UTC().Add(time.Hour).Format(http.TimeFormat)}, "", 503, 1},
		{"budget", []string{"1"}, `,"overall_timeout_ms":100`, 503, 1},
		{"unselected", []string{"0"}, "", 500, 1},
		{"forbidden", []string{"0"}, "", 403, 1},
		{"unauthorized", []string{"0"}, "", 401, 1},
		{"unselected rate limit", []string{"0"}, "", 429, 1},
		{"omitted", []string{"0"}, "omitted", 503, 1},
		{"false", []string{"0"}, "false", 503, 1},
		{"challenge", []string{"0"}, "challenge", 503, 1},
		{"empty challenge", []string{"0"}, "empty challenge", 503, 1},
		{"empty challenge without pause", nil, "empty challenge", 503, 1},
		{"exhausted", []string{"0"}, "", 503, 2},
		{"no header", nil, "", 503, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				for _, value := range test.values {
					w.Header().Add("Retry-After", value)
				}
				if strings.Contains(test.extra, "challenge") {
					value := "challenge"
					if test.extra == "empty challenge" {
						value = ""
					}
					w.Header()["Cf-Mitigated"] = []string{value}
				}
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, "retained")
			}))
			defer upstream.Close()
			fields, extra := retryAfter5xxJSON, ""
			switch test.extra {
			case "omitted":
				fields = strings.Replace(fields, `,"retry_after_5xx":true`, "", 1)
			case "false":
				fields = strings.Replace(fields, `"retry_after_5xx":true`, `"retry_after_5xx":false`, 1)
			default:
				if strings.HasPrefix(test.extra, ",") {
					extra = test.extra
				}
			}
			result := decodeResult(t, postOperation(t, &FetchHandler{Plain: retryFetcher{next: &PlainFetcher{}}}, fmt.Sprintf(`{"request":{"url":%q},%s%s}`, upstream.URL, fields, extra)))
			if calls.Load() != test.calls || result.Status != test.status || result.Body != "retained" || fmt.Sprint(result.Headers.Values("Retry-After")) != fmt.Sprint(test.values) {
				t.Fatalf("calls=%d result=%+v", calls.Load(), result)
			}
		})
	}
}

func TestRetryAfter5xxDelay(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		value string
		want  time.Duration
		ok    bool
	}{
		{"0", 2 * time.Second, true}, {"1", 2 * time.Second, true},
		{"30", 30 * time.Second, true}, {"31", 0, false},
		{now.Add(-time.Hour).Format(http.TimeFormat), 2 * time.Second, true},
		{now.Add(30 * time.Second).Format(http.TimeFormat), 30 * time.Second, true},
		{now.Add(31 * time.Second).Format(http.TimeFormat), 0, false},
	} {
		t.Run(test.value, func(t *testing.T) {
			p := RetryPolicy{BackoffMS: 1000, MaxBackoffMS: 2000, RetryAfter5xx: true}
			delay, ok := policyDelay(p, Result{Status: 503, Headers: http.Header{"Retry-After": {test.value}}}, 1, now)
			if ok != test.ok || (ok && delay != test.want) {
				t.Fatalf("delay=%v allowed=%v", delay, ok)
			}
		})
	}
}

func TestRetryAfter5xxBodyErrorIsTerminal(t *testing.T) {
	o := Operation{Mode: "plain", Requests: []Request{{Method: "GET", URL: "http://fixture.invalid"}}, RetryPolicy: &RetryPolicy{RetryAfter5xx: true, Statuses: []int{503}}}
	if policyFailure(o, Result{Status: 503, Headers: http.Header{"Retry-After": {"0"}}}, io.ErrUnexpectedEOF) {
		t.Fatal("incomplete 503 became replayable")
	}
}

type retryAfter5xxFixture struct{ calls int }

func (f *retryAfter5xxFixture) Fetch(context.Context, Operation) (Result, error) {
	f.calls++
	return Result{Status: 503, Headers: http.Header{"Retry-After": {"30"}}}, nil
}

func TestRetryAfter5xxCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := &retryAfter5xxFixture{}
		o, err := decodeOperation(strings.NewReader(`{"request":{"url":"http://fixture.invalid"},` + retryAfter5xxJSON + `}`))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() { _, err := (retryFetcher{next: fixture}).Fetch(ctx, o); done <- err }()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) || fixture.calls != 1 {
			t.Fatalf("calls=%d error=%v", fixture.calls, err)
		}
	})
}

func TestRetryAfter5xxProxyAffinity(t *testing.T) {
	for _, redirect := range []bool{false, true} {
		t.Run(fmt.Sprintf("redirect=%v", redirect), func(t *testing.T) {
			var calls, starts, other atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if redirect && r.URL.Hostname() == "fixture.invalid" {
					starts.Add(1)
					if r.URL.RequestURI() != "/start?cursor=pear" {
						t.Errorf("original URL changed: %s", r.URL)
					}
					http.Redirect(w, r, "http://localhost/catalog?city=all", http.StatusFound)
					return
				}
				if r.URL.RequestURI() != "/catalog?city=all" {
					t.Errorf("final URL changed: %s", r.URL)
				}
				if calls.Add(1) == 1 {
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(503)
					return
				}
				_, _ = io.WriteString(w, "fixed-exit")
			}))
			defer proxy.Close()
			endpoint, err := url.Parse(proxy.URL)
			if err != nil {
				t.Fatal(err)
			}
			transport := &http.Transport{Proxy: http.ProxyURL(endpoint)}
			defer transport.CloseIdleConnections()
			policy := &hostPolicy{hosts: make(map[string]*hostState), concurrency: 1}
			h := &FetchHandler{proxies: map[string]Fetcher{
				"first": hostLimitedFetcher{next: retryFetcher{next: &PlainFetcher{Transport: transport}}, policy: policy, route: "first"},
				"other": &countingRetryFetcher{calls: &other},
			}, pools: map[string]*proxyPool{"pool": {members: []string{"first", "other"}}}}
			rawURL, fields := "http://fixture.invalid/catalog?city=all", retryAfter5xxJSON
			if redirect {
				rawURL = "http://fixture.invalid/start?cursor=pear"
				fields = strings.Replace(fields, `"retry_after_5xx":true`, `"retry_after_5xx":true,"redirect_hosts":["fixture.invalid","localhost"]`, 1)
			}
			result := decodeResult(t, postOperation(t, h, fmt.Sprintf(`{"proxy":"pool","request":{"url":%q},%s}`, rawURL, fields)))
			if result.Status != 200 || result.Body != "fixed-exit" || calls.Load() != 2 || other.Load() != 0 {
				t.Fatalf("result=%+v first=%d other=%d", result, calls.Load(), other.Load())
			}
			if redirect && starts.Load() != 2 {
				t.Fatalf("original chain was not replayed: %d", starts.Load())
			}
			assertNoHostLeases(t, policy)
		})
	}
}
