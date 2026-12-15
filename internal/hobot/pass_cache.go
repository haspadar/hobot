package hobot

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	// Match host-policy cardinality without tying pass lifetime to circuit state.
	maxCachedPasses     = maxTrackedHosts
	passIdleLifetime    = 30 * time.Minute
	maxConcurrentSolves = 16
	maxCachedPassBytes  = 16 << 20
)

var errSolverBusy = errors.New("solver concurrency limit reached")

type cachedPass struct {
	inner       PassSolver
	timeout     time.Duration
	mu          sync.Mutex
	byHost      map[string]passEntry
	inflight    map[string]*solveCall
	now         func() time.Time
	capacity    int
	idle        time.Duration
	maxInflight int
	bytes       int
}
type passEntry struct {
	pass Pass
	used time.Time
}
type solveCall struct {
	done chan struct{}
	pass Pass
	err  error
}

func newCachedPass(inner PassSolver) *cachedPass {
	return &cachedPass{inner: inner, timeout: 5 * time.Minute, byHost: make(map[string]passEntry), inflight: make(map[string]*solveCall), now: time.Now, capacity: maxCachedPasses, idle: passIdleLifetime, maxInflight: maxConcurrentSolves}
}

func (c *cachedPass) Solve(ctx context.Context, rawURL string) (Pass, error) {
	if err := ctx.Err(); err != nil {
		return Pass{}, err
	}
	host, err := requestHost(rawURL)
	if err != nil {
		return Pass{}, err
	}
	c.mu.Lock()
	now := c.now()
	c.prune(now)
	if entry, ok := c.byHost[host]; ok {
		entry.used = now
		c.byHost[host] = entry
		c.mu.Unlock()
		return entry.pass, nil
	}
	call, ok := c.inflight[host]
	if !ok {
		// Coalescing precedes capacity admission, so a hot in-flight host can always
		// gain another waiter. Never create an unbounded queue or detached goroutine.
		if len(c.inflight) >= c.maxInflight {
			c.mu.Unlock()
			return Pass{}, errSolverBusy
		}
		call = &solveCall{done: make(chan struct{})}
		c.inflight[host] = call
		solveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.timeout)
		go func() { defer cancel(); c.solve(solveCtx, rawURL, host, call) }()
	}
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return Pass{}, ctx.Err()
	case <-call.done:
		return call.pass, call.err
	}
}

func (c *cachedPass) solve(ctx context.Context, rawURL, host string, call *solveCall) {
	pass, err := c.inner.Solve(ctx, rawURL)
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.prune(now)
	if err == nil && ctx.Err() == nil {
		size := passBytes(host, pass)
		if size <= maxCachedPassBytes {
			c.remove(host)
			for len(c.byHost) >= c.capacity || c.bytes+size > maxCachedPassBytes {
				c.evictOldest()
			}
			c.byHost[host] = passEntry{pass: pass, used: now}
			c.bytes += size
		}
	}
	delete(c.inflight, host)
	call.pass, call.err = pass, err
	close(call.done)
}

// Pruning runs under the same mutex as cache access and never touches in-flight
// work. Expired entries cannot be reused, even if the process has been idle.
func (c *cachedPass) prune(now time.Time) {
	for host, entry := range c.byHost {
		if now.Sub(entry.used) >= c.idle {
			c.remove(host)
		}
	}
}
func passBytes(host string, pass Pass) int { return len(host) + len(pass.Cookie) + len(pass.UserAgent) }
func (c *cachedPass) remove(host string) {
	if entry, ok := c.byHost[host]; ok {
		c.bytes -= passBytes(host, entry.pass)
		delete(c.byHost, host)
	}
}
func (c *cachedPass) evictOldest() {
	var oldest string
	var used time.Time
	for host, entry := range c.byHost {
		if oldest == "" || entry.used.Before(used) || (entry.used.Equal(used) && host < oldest) {
			oldest = host
			used = entry.used
		}
	}
	c.remove(oldest)
}
func (c *cachedPass) forget(rawURL string) {
	host, err := requestHost(rawURL)
	if err != nil {
		return
	}
	c.mu.Lock()
	c.remove(host)
	c.mu.Unlock()
}
