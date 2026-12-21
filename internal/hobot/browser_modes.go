package hobot

import (
	"context"
	"errors"
	"runtime"
	"sync"

	"github.com/chromedp/chromedp"
)

// browserModes owns mode-specific processes and their shared operation budget.
// The legacy pool retains the service default, including its display behavior.
type browserModes struct {
	Base64Limit  int
	mu           sync.Mutex
	pools        map[string]*BrowserFetcher
	slots        chan struct{}
	closeDisplay func()
	lifetime     context.Context
	cancel       context.CancelFunc
	closed       bool
}

func newBrowserModes(headed bool, concurrency, limit int) *browserModes {
	lifetime, cancel := context.WithCancel(context.Background())
	legacy := newBrowserFetcher("", headed, concurrency)
	legacy.Base64Limit = limit
	return &browserModes{Base64Limit: limit, pools: map[string]*BrowserFetcher{"": legacy}, slots: legacy.slot, lifetime: lifetime, cancel: cancel}
}

func (m *browserModes) Fetch(ctx context.Context, operation Operation) (Result, error) {
	return m.fetch(ctx, operation, "")
}

func (m *browserModes) fetch(ctx context.Context, operation Operation, proxy string) (Result, error) {
	pool, err := m.pool(ctx, operation.BrowserMode)
	if err != nil {
		return Result{}, err
	}
	return pool.fetch(ctx, operation, proxy)
}

func (m *browserModes) pool(ctx context.Context, mode string) (*BrowserFetcher, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, errors.New("browser transport is closed")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if mode != "" && mode != "headless" && mode != "headed" {
		return nil, errors.New("unknown browser mode")
	}
	if pool := m.pools[mode]; pool != nil {
		return pool, nil
	}
	var options []chromedp.ExecAllocatorOption
	if mode == "headed" && runtime.GOOS == "linux" {
		startup, cancel := context.WithCancel(ctx)
		stop := context.AfterFunc(m.lifetime, cancel)
		env, closeDisplay, err := virtualDisplay(startup)
		stop()
		cancel()
		if err != nil {
			return nil, err
		}
		m.closeDisplay = closeDisplay
		options = append(options, chromedp.Env(env...))
	}
	pool := browserWithOptions("", mode == "headed", cap(m.slots), options...)
	pool.slot = m.slots
	pool.Base64Limit = m.Base64Limit
	m.pools[mode] = pool
	return pool, nil
}

func (m *browserModes) Close() {
	m.cancel()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.closed = true
	for _, pool := range m.pools {
		pool.Close()
	}
	if m.closeDisplay != nil {
		m.closeDisplay()
	}
}
