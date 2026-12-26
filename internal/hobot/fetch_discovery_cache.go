package hobot

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const maxFetchDiscoveryEntries = 1024
const maxFetchDiscoveryFills = 16
const maxFetchDiscoveryBytes = 16 << 20

var errDiscoveryCacheBusy = errors.New("fetch discovery concurrency limit reached")

type fetchDiscoveryKey [sha256.Size]byte

type fetchDiscoveryEntry struct {
	names    []string
	expires  time.Time
	accessed time.Time
	size     int
	headers  map[string]string
}
type fetchDiscoveryResult struct {
	names   []string
	headers map[string]string
}

type fetchDiscoveryFill struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	entry   *fetchDiscoveryEntry
	err     error
}

// Keys are fixed-size digests; retained alias slices have a byte budget and
// active fills have a separate ceiling. Targets and caller headers are not retained.
type fetchDiscoveryCache struct {
	mu          sync.Mutex
	entries     map[fetchDiscoveryKey]*fetchDiscoveryEntry
	fills       map[fetchDiscoveryKey]*fetchDiscoveryFill
	now         func() time.Time
	activeFills int
	bytes       int
}

func (c *fetchDiscoveryCache) time() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}
func (c *fetchDiscoveryCache) get(ctx context.Context, key fetchDiscoveryKey, ttl, budget time.Duration, load func(context.Context) (fetchDiscoveryResult, error)) (*fetchDiscoveryEntry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	now := c.time()
	if c.entries == nil {
		c.entries = make(map[fetchDiscoveryKey]*fetchDiscoveryEntry)
		c.fills = make(map[fetchDiscoveryKey]*fetchDiscoveryFill)
	}
	for k, e := range c.entries {
		if !now.Before(e.expires) {
			c.bytes -= e.size
			delete(c.entries, k)
		}
	}
	if e := c.entries[key]; e != nil && len(e.names) > 0 {
		e.accessed = now
		c.mu.Unlock()
		return e, nil
	}
	fill := c.fills[key]
	if fill == nil {
		if c.activeFills >= maxFetchDiscoveryFills {
			c.mu.Unlock()
			return nil, errDiscoveryCacheBusy
		}
		shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), budget)
		fill = &fetchDiscoveryFill{done: make(chan struct{}), cancel: cancel}
		c.fills[key] = fill
		c.activeFills++
		go c.load(shared, key, ttl, load, fill)
	}
	fill.waiters++
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		fill.waiters--
		if fill.waiters == 0 {
			if c.fills[key] == fill {
				delete(c.fills, key)
			}
			fill.cancel()
		}
		c.mu.Unlock()
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-fill.done:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return fill.entry, fill.err
	}
}
func (c *fetchDiscoveryCache) load(ctx context.Context, key fetchDiscoveryKey, ttl time.Duration, load func(context.Context) (fetchDiscoveryResult, error), fill *fetchDiscoveryFill) {
	defer fill.cancel()
	result, err := load(ctx)
	names := result.names
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err == nil && len(names) == 0 {
		err = errNoDiscoveredProxy
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.activeFills--
	if c.fills[key] == fill {
		delete(c.fills, key)
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	fill.err = err
	if err == nil {
		now := c.time()
		size := len(names) * 16
		for _, name := range names {
			size += len(name)
		}
		headers := safeDiscoveryHeaders(result.headers)
		for name, value := range headers {
			size += 32 + len(name) + len(value)
		}
		fill.entry = &fetchDiscoveryEntry{names: slices.Clone(names), headers: headers, expires: now.Add(ttl), accessed: now, size: size}
		if fill.waiters > 0 && size <= maxFetchDiscoveryBytes {
			if old := c.entries[key]; old != nil {
				c.bytes -= old.size
				delete(c.entries, key)
			}
			for len(c.entries) >= maxFetchDiscoveryEntries || c.bytes+size > maxFetchDiscoveryBytes {
				var oldest fetchDiscoveryKey
				var at time.Time
				for k, e := range c.entries {
					if at.IsZero() || e.accessed.Before(at) {
						oldest, at = k, e.accessed
					}
				}
				c.bytes -= c.entries[oldest].size
				delete(c.entries, oldest)
			}
			c.entries[key] = fill.entry
			c.bytes += size
		}
	}
	close(fill.done)
}
func (c *fetchDiscoveryCache) names(key fetchDiscoveryKey, e *fetchDiscoveryEntry) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A previously admitted operation may retain its old generation, but neither
	// its retries nor its refusals modify a newly discovered generation.
	return slices.Clone(e.names)
}
func (h *FetchHandler) excludeDiscoveredRoute(o Operation, result Result) {
	if o.discoveryEntry == nil || result.Status != http.StatusForbidden || !sameUpstreamHost(o.Requests[0], result, nil) {
		return
	}
	c := &h.selectionCache
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[o.discoveryKey]
	if e != o.discoveryEntry {
		return
	}
	slot := h.rotation.byName[o.Proxy]
	e.names = slices.DeleteFunc(e.names, func(name string) bool { return h.rotation.byName[name] == slot })
}
func fetchDiscoveryCacheKey(o Operation) fetchDiscoveryKey {
	target, _ := url.Parse(o.Requests[0].URL)
	host := strings.ToLower(strings.TrimSuffix(target.Hostname(), "."))
	port := target.Port()
	if port == "" {
		if target.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	ttl, _ := o.Discover.ttl()
	data, _ := json.Marshal(struct {
		Scheme, Host, Port string
		TTL                time.Duration
		Contains, Matches  *string
	}{target.Scheme, host, port, ttl, o.Discover.Contains, o.Discover.Matches})
	return sha256.Sum256(data)
}
func (h *FetchHandler) selectDiscoveredRoutes(w http.ResponseWriter, ctx context.Context, o *Operation) (time.Duration, error) {
	policy := h.httpDiscoveryPolicy(discoveryRequest{}, true)
	budget := o.timeout()
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(policy.Budget.Duration + budget + 5*time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, &publicFetchError{"cannot set discovery response deadline", err}
	}
	// Delay precedes the very first source contact. Suspend only the diagnostic
	// interval, never refund the delay or restart the caller's overall deadline.
	delay, cancel := context.WithTimeout(ctx, budget)
	deadline, _ := delay.Deadline()
	err := consumePlainDelay(delay, o)
	remaining := time.Until(deadline)
	cancel()
	if err != nil {
		return 0, err
	}
	if remaining <= 0 {
		return 0, context.DeadlineExceeded
	}
	key := fetchDiscoveryCacheKey(*o)
	ttl, _ := o.Discover.ttl()
	checks, _ := o.Discover.checks()
	target := o.Requests[0].URL
	entry, err := h.selectionCache.get(ctx, key, ttl, policy.Budget.Duration, func(ctx context.Context) (fetchDiscoveryResult, error) {
		response, err := h.discoverHTTPRoutes(ctx, discoveryRequest{URL: target}, checks, policy, true)
		return fetchDiscoveryResult{names: response.Proxies, headers: response.headers}, err
	})
	if err != nil {
		return 0, err
	}
	o.discoveryKey, o.discoveryEntry = key, entry
	requests := slices.Clone(o.Requests)
	requests[0].Headers = mergeDiscoveryHeaders(requests[0].Headers, entry.headers)
	o.Requests = requests
	return remaining, nil
}

// Only these captured, noncredential identity fields may cross from diagnostics
// to the actual fetch. Never cache or merge arbitrary caller header values.
func safeDiscoveryHeaders(captured map[string]string) map[string]string {
	safe := make(map[string]string, 3)
	for _, name := range []string{"User-Agent", "Accept", "Accept-Language"} {
		if value, ok := captured[name]; ok {
			safe[name] = value
		}
	}
	return safe
}
func mergeDiscoveryHeaders(caller, captured map[string]string) map[string]string {
	headers := maps.Clone(caller)
	if headers == nil {
		headers = make(map[string]string)
	}
	for name, value := range captured {
		overridden := false
		for supplied := range caller {
			if strings.EqualFold(name, supplied) {
				overridden = true
				break
			}
		}
		if !overridden {
			headers[name] = value
		}
	}
	return headers
}
