package hobot

import (
	"context"
	"errors"
	"net/url"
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

func (c *cachedPass) Solve(ctx context.Context, rawURL string, proxy *url.URL) (Pass, error) {
	if err := ctx.Err(); err != nil {
		return Pass{}, err
	}
	host, err := requestHost(rawURL)
	if err != nil {
		return Pass{}, err
	}
	key := passKey(host, proxy)
	c.mu.Lock()
	now := c.now()
	c.prune(now)
	if entry, ok := c.byHost[key]; ok {
		entry.used = now
		c.byHost[key] = entry
		c.mu.Unlock()
		return entry.pass, nil
	}
	call, ok := c.inflight[key]
	if !ok {
		// Coalescing precedes capacity admission, so a hot in-flight host can always
		// gain another waiter. Never create an unbounded queue or detached goroutine.
		if len(c.inflight) >= c.maxInflight {
			c.mu.Unlock()
			return Pass{}, errSolverBusy
		}
		call = &solveCall{done: make(chan struct{})}
		c.inflight[key] = call
		solveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.timeout)
		go func() { defer cancel(); c.solve(solveCtx, rawURL, key, proxy, call) }()
	}
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return Pass{}, ctx.Err()
	case <-call.done:
		return call.pass, call.err
	}
}

func (c *cachedPass) solve(ctx context.Context, rawURL, key string, proxy *url.URL, call *solveCall) {
	pass, err := c.inner.Solve(ctx, rawURL, proxy)
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.prune(now)
	if err == nil && ctx.Err() == nil {
		size := passBytes(key, pass)
		if size <= maxCachedPassBytes {
			c.remove(key)
			for len(c.byHost) >= c.capacity || c.bytes+size > maxCachedPassBytes {
				c.evictOldest()
			}
			c.byHost[key] = passEntry{pass: pass, used: now}
			c.bytes += size
		}
	}
	delete(c.inflight, key)
	call.pass, call.err = pass, err
	close(call.done)
}

// Pruning runs under the same mutex as cache access and never touches in-flight
// work. Expired entries cannot be reused, even if the process has been idle.
func (c *cachedPass) prune(now time.Time) {
	for key, entry := range c.byHost {
		if now.Sub(entry.used) >= c.idle {
			c.remove(key)
		}
	}
}
func passBytes(key string, pass Pass) int { return len(key) + len(pass.Cookie) + len(pass.UserAgent) }
func (c *cachedPass) remove(key string) {
	if entry, ok := c.byHost[key]; ok {
		c.bytes -= passBytes(key, entry.pass)
		delete(c.byHost, key)
	}
}
func (c *cachedPass) evictOldest() {
	var oldest string
	var used time.Time
	for key, entry := range c.byHost {
		if oldest == "" || entry.used.Before(used) || (entry.used.Equal(used) && key < oldest) {
			oldest = key
			used = entry.used
		}
	}
	c.remove(oldest)
}
func (c *cachedPass) forget(rawURL string, proxy *url.URL) {
	host, err := requestHost(rawURL)
	if err != nil {
		return
	}
	c.mu.Lock()
	c.remove(passKey(host, proxy))
	c.mu.Unlock()
}

// passKey изолирует пропуски по хосту и маршруту прокси: пропуск привязан к
// выходному IP, и пропуск, полученный через один маршрут, не действует через другой.
func passKey(host string, proxy *url.URL) string {
	if proxy == nil {
		return host
	}
	return host + "\x00" + proxy.String()
}
