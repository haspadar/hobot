package hobot

import (
	"context"
	"encoding/base64"
	"net/http"
	"time"
)

// Forbidden retries belong to the service, outside route-specific executors.
// A browser refusal is marked before actions so later responses cannot replay them.
func (h *FetchHandler) fetchForbidden(ctx context.Context, o Operation, route string, first Fetcher) (Result, error) {
	if delayErr := consumePlainDelay(ctx, &o); delayErr != nil {
		return Result{}, delayErr
	}
	eligible := h.forbiddenEligible(o, route)
	used := make(map[*proxySlot]bool)
	limit := h.forbiddenRetryLimit(o)
	remaining := limit
	var pendingName string
	var pendingRelease func()
	defer func() {
		if pendingRelease != nil {
			pendingRelease()
		}
	}()
	if eligible {
		used[h.rotation.byName[o.Proxy]] = true
		if o.Mode == "browser" && o.BodyEncoding == "base64" {
			ctx = context.WithValue(ctx, forbiddenBodyKey{}, func() bool {
				if remaining == 0 {
					return false
				}
				if pendingRelease == nil {
					pendingName, pendingRelease = h.reserveForbiddenOperation(o, route, used)
				}
				return pendingRelease != nil
			})
		}
	}
	result, err := first.Fetch(ctx, o)
	h.excludeDiscoveredRoute(o, result)
	if ctx.Err() != nil && err == nil {
		return Result{}, ctx.Err()
	}
	if !eligible {
		return result, err
	}
	for range limit {
		facts := responseFactsFor(result, err)
		if err != nil || ctx.Err() != nil || result.Status != http.StatusForbidden || facts.challenge || facts.retryAfter || forbiddenChallengeBody(result) ||
			!sameUpstreamHost(o.Requests[0], result, err) || (o.Mode == "browser" && !result.initialForbidden) {
			return result, err
		}
		name, release := pendingName, pendingRelease
		pendingName, pendingRelease = "", nil
		if release == nil {
			name, release = h.reserveForbiddenOperation(o, route, used)
		}
		if release == nil {
			return result, err
		}
		at := time.Now().Add(retryDelay)
		if deadline, ok := ctx.Deadline(); ok && !at.Before(deadline) {
			release()
			return result, err
		}
		if waitErr := waitUntil(ctx, at); waitErr != nil {
			release()
			return Result{}, waitErr
		}
		o.Proxy = name
		// Do not add a transient legacy retry to each alternate endpoint attempt.
		if o.Mode == "plain" {
			o.Retry = optionalBool{set: true}
		}
		next, nextErr := h.operationFetcher(o)
		if nextErr != nil {
			release()
			return result, err
		}
		remaining--
		nextResult, nextErr := next.Fetch(ctx, o)
		h.excludeDiscoveredRoute(o, nextResult)
		release()
		if ctx.Err() != nil && nextErr == nil {
			return Result{}, ctx.Err()
		}
		result, err = nextResult, nextErr
	}
	return result, err
}

func (h *FetchHandler) reserveForbiddenOperation(o Operation, route string, used map[*proxySlot]bool) (string, func()) {
	if o.Proxies != nil || o.Discover.enabled {
		return h.rotation.reserveSelected(o.Mode, h.fetchRouteNames(o), used)
	}
	return h.reserveForbidden(o.Mode, route, used)
}

func (h *FetchHandler) reserveForbidden(mode, route string, used map[*proxySlot]bool) (string, func()) {
	r := h.rotation
	r.mu.Lock()
	defer r.mu.Unlock()
	for offset := range len(r.order) {
		i := (r.next + offset) % len(r.order)
		name := r.order[i]
		slot := r.byName[name]
		if pool := h.pools[route]; pool != nil {
			allowed := false
			for _, member := range pool.members {
				allowed = allowed || r.byName[member] == slot
			}
			if !allowed {
				continue
			}
		}
		if used[slot] || slot.active != 0 || (mode == "browser" && !slot.browserCompatible) {
			continue
		}
		// order contains canonical aliases; pool membership compares endpoint slots.
		used[slot] = true
		slot.active++
		r.next = (i + 1) % len(r.order)
		return name, func() { r.mu.Lock(); slot.active--; r.mu.Unlock() }
	}
	return "", nil
}

type forbiddenBodyKey struct{}

func (h *FetchHandler) forbiddenEligible(o Operation, route string) bool {
	return h.forbiddenRetryLimit(o) > 0 && h.rotation != nil && !o.directRoute &&
		o.RetryPolicy == nil && (!o.Retry.set || o.Retry.value) &&
		(safeRetryOperation(o) || safeBrowserRetryOperation(o)) &&
		!o.Requests[0].Cloudflare && o.Requests[0].Solver == "" &&
		(route == "" || h.pools[route] != nil || o.Proxies != nil || o.Discover.enabled)
}

func forbiddenChallengeBody(result Result) bool {
	body := result.Body
	if result.BodyEncoding == "base64" {
		if len(body) > base64.StdEncoding.EncodedLen(maxOutput) {
			return true
		}
		decoded, err := base64.StdEncoding.DecodeString(body)
		if err != nil || len(decoded) > maxOutput {
			return true
		}
		body = string(decoded)
	}
	return challengeBody(body)
}

func (h *FetchHandler) forbiddenRetryLimit(o Operation) int {
	if o.ForbiddenRetries != nil {
		return *o.ForbiddenRetries
	}
	return h.forbiddenRetries
}
