package hobot

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestPassCacheLRUAndIdleExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		solver := &countingSolver{pass: Pass{Cookie: "cf_clearance=x", UserAgent: "ua"}}
		cache := newCachedPass(solver)
		cache.capacity = 2
		cache.idle = time.Minute
		solve := func(host string) {
			t.Helper()
			if _, err := cache.Solve(t.Context(), "https://"+host+".invalid", nil); err != nil {
				t.Fatal(err)
			}
		}
		solve("a")
		time.Sleep(time.Second)
		solve("b")
		time.Sleep(time.Second)
		solve("a")
		time.Sleep(time.Second)
		solve("c")
		if _, ok := cache.byHost["b.invalid"]; ok {
			t.Fatal("least recently used entry retained")
		}
		time.Sleep(59 * time.Second)
		solve("c")
		if len(cache.byHost) != 1 || solver.calls != 3 {
			t.Fatalf("entries=%d calls=%d", len(cache.byHost), solver.calls)
		}
		time.Sleep(time.Minute)
		solve("c")
		if solver.calls != 4 {
			t.Fatalf("idle entry reused: calls=%d", solver.calls)
		}
	})
}

func TestPassCacheBoundsColdWorkAndPreservesWaiters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		var calls atomic.Int32
		cache := newCachedPass(solverFunc(func(ctx context.Context, _ string, _ *url.URL) (Pass, error) {
			calls.Add(1)
			select {
			case <-release:
				return Pass{Cookie: "x", UserAgent: "ua"}, nil
			case <-ctx.Done():
				return Pass{}, ctx.Err()
			}
		}))
		cache.maxInflight = 1
		leader, cancel := context.WithCancel(t.Context())
		defer cancel()
		first := make(chan error, 1)
		go func() { _, err := cache.Solve(leader, "https://a.invalid", nil); first <- err }()
		synctest.Wait()
		follower, cancelFollower := context.WithCancel(t.Context())
		defer cancelFollower()
		second := make(chan error, 1)
		go func() { _, err := cache.Solve(follower, "https://a.invalid", nil); second <- err }()
		synctest.Wait()
		cancel()
		cancelFollower()
		synctest.Wait()
		if !errors.Is(<-first, context.Canceled) || !errors.Is(<-second, context.Canceled) {
			t.Fatal("waiters did not cancel independently")
		}
		if _, err := cache.Solve(t.Context(), "https://b.invalid", nil); !errors.Is(err, errSolverBusy) {
			t.Fatalf("capacity error=%v", err)
		}
		third := make(chan error, 1)
		go func() { _, err := cache.Solve(t.Context(), "https://a.invalid", nil); third <- err }()
		synctest.Wait()
		if calls.Load() != 1 || len(cache.inflight) != 1 {
			t.Fatalf("calls=%d in-flight=%d", calls.Load(), len(cache.inflight))
		}
		close(release)
		synctest.Wait()
		if err := <-third; err != nil {
			t.Fatal(err)
		}
		if _, err := cache.Solve(t.Context(), "https://b.invalid", nil); err != nil {
			t.Fatal(err)
		}
		if calls.Load() != 2 || len(cache.inflight) != 0 {
			t.Fatalf("calls=%d in-flight=%d", calls.Load(), len(cache.inflight))
		}
	})
}

func TestPassCacheDetachedTimeoutReleasesCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cache := newCachedPass(solverFunc(func(ctx context.Context, _ string, _ *url.URL) (Pass, error) { <-ctx.Done(); return Pass{}, ctx.Err() }))
		cache.maxInflight = 1
		cache.timeout = time.Minute
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { _, err := cache.Solve(ctx, "https://a.invalid", nil); done <- err }()
		synctest.Wait()
		cancel()
		synctest.Wait()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("waiter error=%v", err)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(cache.inflight) != 0 || len(cache.byHost) != 0 {
			t.Fatalf("in-flight=%d retained=%d", len(cache.inflight), len(cache.byHost))
		}
	})
}

func TestPassCacheByteBudgetAndOversize(t *testing.T) {
	for _, size := range []int{1 << 20, maxCachedPassBytes + 1} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			cache := newCachedPass(&countingSolver{pass: Pass{Cookie: strings.Repeat("x", size), UserAgent: "ua"}})
			for i := range 18 {
				if _, err := cache.Solve(t.Context(), fmt.Sprintf("https://h%d.invalid", i), nil); err != nil {
					t.Fatal(err)
				}
			}
			if cache.bytes > maxCachedPassBytes || len(cache.byHost) > 15 {
				t.Fatalf("bytes=%d entries=%d", cache.bytes, len(cache.byHost))
			}
			if size > maxCachedPassBytes && len(cache.byHost) != 0 {
				t.Fatal("oversized pass cached")
			}
		})
	}
}

func TestPassCacheCapacityMeasurement(t *testing.T) {
	solver := &countingSolver{pass: Pass{Cookie: strings.Repeat("x", 1024), UserAgent: strings.Repeat("u", 128)}}
	cache := newCachedPass(solver)
	for i := range 2 * maxTrackedHosts {
		if _, err := cache.Solve(t.Context(), fmt.Sprintf("https://h%04d.invalid", i), nil); err != nil {
			t.Fatal(err)
		}
	}
	before := solver.calls
	for i := range maxTrackedHosts {
		if _, err := cache.Solve(t.Context(), fmt.Sprintf("https://h%04d.invalid", i+maxTrackedHosts), nil); err != nil {
			t.Fatal(err)
		}
	}
	if solver.calls != before || len(cache.byHost) != maxCachedPasses || len(cache.inflight) != 0 {
		t.Fatalf("calls=%d/%d retained=%d in-flight=%d", solver.calls, before, len(cache.byHost), len(cache.inflight))
	}
	t.Logf("synthetic 2048 cold hosts + 1024 retained hits: entries=%d logical string bytes=%d solver calls=%d", len(cache.byHost), cache.bytes, solver.calls)
}

func BenchmarkPassCacheWorkingSet(b *testing.B) {
	cache := newCachedPass(solverFunc(func(context.Context, string, *url.URL) (Pass, error) {
		return Pass{Cookie: strings.Repeat("x", 1024), UserAgent: strings.Repeat("u", 128)}, nil
	}))
	b.ReportAllocs()
	for i := range b.N {
		if _, err := cache.Solve(b.Context(), fmt.Sprintf("https://h%04d.invalid", i%(2*maxTrackedHosts)), nil); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(len(cache.byHost)), "entries")
	b.ReportMetric(float64(cache.bytes), "retained-string-bytes")
}
