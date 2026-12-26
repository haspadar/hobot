package hobot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func cacheKey(n int) fetchDiscoveryKey {
	return fetchDiscoveryKey{byte(n), byte(n >> 8), byte(n >> 16)}
}
func cacheWaiters(t *testing.T, c *fetchDiscoveryCache, key fetchDiscoveryKey, n int) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		c.mu.Lock()
		f := c.fills[key]
		ready := f != nil && f.waiters == n
		c.mu.Unlock()
		if ready {
			return
		}
		select {
		case <-deadline.C:
			t.Fatalf("waiters did not reach %d", n)
		default:
			runtime.Gosched()
		}
	}
}
func cacheLoad(t *testing.T, c *fetchDiscoveryCache, key fetchDiscoveryKey, ttl time.Duration, names []string) *fetchDiscoveryEntry {
	t.Helper()
	entry, err := c.get(t.Context(), key, ttl, time.Minute, func(context.Context) (fetchDiscoveryResult, error) { return fetchDiscoveryResult{names: names}, nil })
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestFetchDiscoveryCacheExpiryAndLRU(t *testing.T) {
	var clock atomic.Int64
	clock.Store(int64(time.Hour))
	c := &fetchDiscoveryCache{now: func() time.Time { return time.Unix(0, clock.Load()) }}
	first := cacheLoad(t, c, cacheKey(0), time.Hour, []string{"a"})
	clock.Add(int64(time.Minute))
	if again := cacheLoad(t, c, cacheKey(0), time.Hour, []string{"wrong"}); again != first {
		t.Fatal("cache miss before expiry")
	}
	clock.Add(int64(time.Hour))
	if again := cacheLoad(t, c, cacheKey(0), time.Hour, []string{"b"}); again == first || again.names[0] != "b" {
		t.Fatal("expired entry reused")
	}
	for i := 1; i < maxFetchDiscoveryEntries; i++ {
		clock.Add(1)
		cacheLoad(t, c, cacheKey(i), time.Hour, []string{"a"})
	}
	clock.Add(1)
	cacheLoad(t, c, cacheKey(0), time.Hour, []string{"wrong"})
	clock.Add(1)
	cacheLoad(t, c, cacheKey(maxFetchDiscoveryEntries), time.Hour, []string{"b"})
	if len(c.entries) != maxFetchDiscoveryEntries || c.entries[cacheKey(0)] == nil || c.entries[cacheKey(1)] != nil {
		t.Fatal("LRU did not preserve the recently used entry")
	}
}

func TestFetchDiscoveryCacheCoalescesAndCancelsIndependently(t *testing.T) {
	c := &fetchDiscoveryCache{}
	key := cacheKey(0)
	entered := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	load := func(ctx context.Context) (fetchDiscoveryResult, error) {
		calls.Add(1)
		close(entered)
		select {
		case <-release:
			return fetchDiscoveryResult{names: []string{"a"}}, nil
		case <-ctx.Done():
			return fetchDiscoveryResult{}, ctx.Err()
		}
	}
	leader, cancel := context.WithCancel(t.Context())
	defer cancel()
	first := make(chan error, 1)
	go func() { _, err := c.get(leader, key, time.Hour, time.Minute, load); first <- err }()
	<-entered
	second := make(chan *fetchDiscoveryEntry, 1)
	go func() {
		e, err := c.get(t.Context(), key, time.Hour, time.Minute, load)
		if err != nil {
			t.Error(err)
		}
		second <- e
	}()
	cacheWaiters(t, c, key, 2)
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	close(release)
	if e := <-second; e == nil || len(e.names) != 1 {
		t.Fatal("remaining waiter lost result")
	}
	if calls.Load() != 1 {
		t.Fatalf("fills=%d", calls.Load())
	}
}

func TestFetchDiscoveryCacheCancelledFillCannotCaptureNewWaiter(t *testing.T) {
	c := &fetchDiscoveryCache{}
	key := cacheKey(0)
	entered := make(chan struct{})
	cancelled := make(chan struct{})
	releaseOld := make(chan struct{})
	oldFinished := make(chan struct{})
	oldContext, cancel := context.WithCancel(t.Context())
	defer cancel()
	oldResult := make(chan error, 1)
	go func() {
		_, err := c.get(oldContext, key, time.Hour, time.Minute, func(ctx context.Context) (fetchDiscoveryResult, error) {
			close(entered)
			<-ctx.Done()
			close(cancelled)
			<-releaseOld
			return fetchDiscoveryResult{names: []string{"old"}}, nil
		})
		oldResult <- err
	}()
	<-entered
	c.mu.Lock()
	oldFill := c.fills[key]
	c.mu.Unlock()
	cancel()
	if err := <-oldResult; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	<-cancelled
	newEntered := make(chan struct{})
	releaseNew := make(chan struct{})
	result := make(chan *fetchDiscoveryEntry, 1)
	go func() {
		e, err := c.get(t.Context(), key, time.Hour, time.Minute, func(context.Context) (fetchDiscoveryResult, error) {
			close(newEntered)
			<-releaseNew
			return fetchDiscoveryResult{names: []string{"new"}}, nil
		})
		if err != nil {
			t.Error(err)
		}
		result <- e
	}()
	select {
	case <-newEntered:
	case <-time.After(5 * time.Second):
		close(releaseOld)
		close(releaseNew)
		t.Fatal("new caller joined cancelled fill")
	}
	c.mu.Lock()
	newFill := c.fills[key]
	c.mu.Unlock()
	go func() { <-oldFill.done; close(oldFinished) }()
	close(releaseOld)
	<-oldFinished
	c.mu.Lock()
	retained := c.fills[key] == newFill
	c.mu.Unlock()
	if !retained {
		close(releaseNew)
		<-result
		t.Fatal("old completion deleted new fill")
	}
	close(releaseNew)
	e := <-result
	if e == nil || len(e.names) != 1 || e.names[0] != "new" {
		t.Fatal("new generation lost")
	}
	if c.entries[key] != e {
		t.Fatal("old completion replaced new generation")
	}
}

func TestFetchDiscoveryCacheFillLimitIncludesCancelledWork(t *testing.T) {
	c := &fetchDiscoveryCache{}
	release := make(chan struct{})
	defer close(release)
	done := make(chan error, maxFetchDiscoveryFills)
	for i := range maxFetchDiscoveryFills {
		entered := make(chan struct{})
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			_, err := c.get(ctx, cacheKey(i), time.Hour, time.Minute, func(ctx context.Context) (fetchDiscoveryResult, error) {
				close(entered)
				<-ctx.Done()
				<-release
				return fetchDiscoveryResult{}, ctx.Err()
			})
			done <- err
		}()
		<-entered
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	_, err := c.get(t.Context(), cacheKey(100), time.Hour, time.Minute, func(context.Context) (fetchDiscoveryResult, error) {
		t.Error("exceeded fill limit")
		return fetchDiscoveryResult{}, nil
	})
	if !errors.Is(err, errDiscoveryCacheBusy) {
		t.Fatal(err)
	}
}

func TestFetchDiscoveryCacheMemoryBounds(t *testing.T) {
	c := &fetchDiscoveryCache{}
	// One entry may contain more than 256 configured endpoints when proxy_limit=0.
	names := make([]string, 257)
	for i := range names {
		names[i] = fmt.Sprintf("route%d", i)
	}
	entry := cacheLoad(t, c, cacheKey(0), time.Hour, names)
	if len(entry.names) != 257 {
		t.Fatalf("aliases=%d", len(entry.names))
	}
	large := make([]string, 8192)
	for i := range large {
		large[i] = strings.Repeat("a", 64)
	}
	for i := 1; i < 40; i++ {
		cacheLoad(t, c, cacheKey(i), time.Hour, large)
	}
	if c.bytes > maxFetchDiscoveryBytes || len(c.entries) >= 40 {
		t.Fatalf("bytes=%d entries=%d", c.bytes, len(c.entries))
	}
	oversize := []string{strings.Repeat("x", maxFetchDiscoveryBytes+1)}
	cacheLoad(t, c, cacheKey(100), time.Hour, oversize)
	if c.entries[cacheKey(100)] != nil {
		t.Fatal("oversized entry was retained")
	}
}

func TestFetchDiscoveryCacheFailureDoesNotPersist(t *testing.T) {
	for _, failure := range []error{nil, errors.New("fixture failure")} {
		c := &fetchDiscoveryCache{}
		_, err := c.get(t.Context(), cacheKey(0), time.Hour, time.Minute, func(context.Context) (fetchDiscoveryResult, error) { return fetchDiscoveryResult{}, failure })
		if err == nil || len(c.entries) != 0 {
			t.Fatalf("err=%v entries=%d", err, len(c.entries))
		}
		if entry := cacheLoad(t, c, cacheKey(0), time.Hour, []string{"a"}); entry == nil {
			t.Fatal("could not retry failed fill")
		}
	}
}

func TestFetchDiscoveryCacheStaleForbiddenCannotInvalidateNewGeneration(t *testing.T) {
	h := rotationHandler(t, proxyConfig{Proxies: map[string]string{"a": rotationEndpoint(t, "pear")}})
	var clock atomic.Int64
	clock.Store(int64(time.Hour))
	h.selectionCache.now = func() time.Time { return time.Unix(0, clock.Load()) }
	key := cacheKey(0)
	old := cacheLoad(t, &h.selectionCache, key, time.Hour, []string{"a"})
	clock.Add(int64(2 * time.Hour))
	fresh := cacheLoad(t, &h.selectionCache, key, time.Hour, []string{"a"})
	op := Operation{Proxy: "a", Requests: []Request{{URL: "http://fixture.invalid/"}}, discoveryKey: key, discoveryEntry: old}
	h.excludeDiscoveredRoute(op, Result{Status: http.StatusForbidden})
	if len(h.selectionCache.names(key, fresh)) != 1 {
		t.Fatal("old response invalidated new generation")
	}
	op.discoveryEntry = fresh
	h.excludeDiscoveredRoute(op, Result{Status: http.StatusForbidden})
	if len(h.selectionCache.names(key, fresh)) != 0 {
		t.Fatal("current refusal did not exclude route")
	}
}

func TestFetchSelectionDiscoveryFinalForbiddenExclusionAndRefresh(t *testing.T) {
	c := shippedConfiguration()
	c.Proxies = map[string]string{"a": rotationEndpoint(t, "pear"), "b": rotationEndpoint(t, "pear"), "c": rotationEndpoint(t, "pear")}
	c.Serve.ForbiddenRetries = 1
	h := discoveryHandlerFixture(t, c)
	var fills, attempts atomic.Int32
	h.discoveryCapture = func(ctx context.Context, target string) (map[string]string, error) {
		fills.Add(1)
		return testBrowserHeaders(ctx, target)
	}
	for name := range h.proxies {
		h.proxies[name] = selectionFetchFunc(func(context.Context, Operation) (Result, error) {
			attempts.Add(1)
			return Result{Status: 403, Body: "refused"}, nil
		})
	}
	request := `{"discover":true,"request":{"url":"http://fixture.invalid/page"}}`
	for i, want := range []int32{2, 3, 5} {
		got := decodeResult(t, postOperation(t, h, request))
		if got.Status != 403 || attempts.Load() != want {
			t.Fatalf("request=%d status=%d attempts=%d", i, got.Status, attempts.Load())
		}
		wantFills := int32(1)
		if i == 2 {
			wantFills = 2
		}
		if fills.Load() != wantFills {
			t.Fatalf("request=%d fills=%d", i, fills.Load())
		}
	}
}

func TestFetchSelectionDiscoveryBusyPreservesCache(t *testing.T) {
	c := shippedConfiguration()
	c.Proxies = map[string]string{"a": rotationEndpoint(t, "pear")}
	h := discoveryHandlerFixture(t, c)
	var fills atomic.Int32
	h.discoveryCapture = func(ctx context.Context, target string) (map[string]string, error) {
		fills.Add(1)
		return testBrowserHeaders(ctx, target)
	}
	request := `{"discover":true,"request":{"url":"http://fixture.invalid/page"}}`
	decodeResult(t, postOperation(t, h, request))
	occupied := Operation{Proxy: "a", Mode: "plain"}
	release, err := h.rotation.reserve(&occupied)
	if err != nil {
		t.Fatal(err)
	}
	got := postOperation(t, h, request)
	release()
	if got.Code != 503 {
		t.Fatalf("status=%d body=%s", got.Code, got.Body)
	}
	decodeResult(t, postOperation(t, h, request))
	if fills.Load() != 1 {
		t.Fatalf("busy proxy caused refresh: %d", fills.Load())
	}
}

func TestFetchDiscoveryCacheHeaderMemoryBounds(t *testing.T) {
	c := &fetchDiscoveryCache{}
	huge := strings.Repeat("a", maxFetchDiscoveryBytes+1)
	entry, err := c.get(t.Context(), cacheKey(0), time.Hour, time.Minute, func(context.Context) (fetchDiscoveryResult, error) {
		return fetchDiscoveryResult{names: []string{"a"}, headers: map[string]string{"User-Agent": huge, "Cookie": "private"}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if entry == nil || len(entry.headers) != 1 || entry.headers["Cookie"] != "" || c.entries[cacheKey(0)] != nil {
		t.Fatal("header storage did not obey bounds and safe whitelist")
	}
}

func TestFetchSelectionDiscoveryRefusalWithRecoveryDisabled(t *testing.T) {
	for _, extra := range []string{`,"retry":false`, `,"forbidden_retries":0`, `,"retry_policy":{"attempts":3,"backoff_ms":1}`} {
		t.Run(extra, func(t *testing.T) {
			c := shippedConfiguration()
			c.Proxies = map[string]string{"a": rotationEndpoint(t, "pear")}
			h := discoveryHandlerFixture(t, c)
			var fills, attempts atomic.Int32
			h.discoveryCapture = func(ctx context.Context, target string) (map[string]string, error) {
				fills.Add(1)
				return testBrowserHeaders(ctx, target)
			}
			h.proxies["a"] = selectionFetchFunc(func(context.Context, Operation) (Result, error) {
				attempts.Add(1)
				return Result{Status: 403, Body: "refused"}, nil
			})
			for range 2 {
				got := decodeResult(t, postOperation(t, h, `{"discover":true,"request":{"url":"http://fixture.invalid/"}`+extra+`}`))
				if got.Status != 403 {
					t.Fatal(got)
				}
			}
			if fills.Load() != 2 || attempts.Load() != 2 {
				t.Fatalf("fills=%d attempts=%d", fills.Load(), attempts.Load())
			}
		})
	}
}
