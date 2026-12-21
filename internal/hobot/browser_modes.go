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
	Base64Limit              int
	startDisplay             func(context.Context) ([]string, func(), error)
	closeOnce                sync.Once
	displayGate              chan struct{}
	legacy, headless, headed *BrowserFetcher
	slots                    chan struct{}
	closeDisplay             func()
	lifetime                 context.Context
	cancel                   context.CancelFunc
}

func newBrowserModes(headed bool, concurrency, limit int) *browserModes {
	lifetime, cancel := context.WithCancel(context.Background())
	legacy := newBrowserFetcher("", headed, concurrency)
	legacy.Base64Limit = limit
	m := &browserModes{Base64Limit: limit, legacy: legacy, headless: legacy, slots: legacy.slot, lifetime: lifetime, cancel: cancel, displayGate: make(chan struct{}, 1)}
	if headed {
		m.headless = newBrowserFetcher("", false, concurrency)
		m.headless.slot = m.slots
		m.headless.Base64Limit = limit
	}
	if runtime.GOOS == "linux" {
		m.startDisplay = virtualDisplay
	}
	return m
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if m.lifetime.Err() != nil {
		return nil, errors.New("browser transport is closed")
	}
	switch mode {
	case "":
		return m.legacy, nil
	case "headless":
		return m.headless, nil
	case "headed":
		return m.headedPool(ctx)
	default:
		return nil, errors.New("unknown browser mode")
	}
}

// Only headed requests wait for display startup. Each waiter keeps its deadline.
func (m *browserModes) headedPool(ctx context.Context) (*BrowserFetcher, error) {
	select {
	case m.displayGate <- struct{}{}:
		defer func() { <-m.displayGate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-m.lifetime.Done():
		return nil, errors.New("browser transport is closed")
	}
	if m.lifetime.Err() != nil {
		return nil, errors.New("browser transport is closed")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if m.headed != nil {
		return m.headed, nil
	}
	var options []chromedp.ExecAllocatorOption
	if m.startDisplay != nil {
		startup, cancel := context.WithCancel(ctx)
		stop := context.AfterFunc(m.lifetime, cancel)
		env, closeDisplay, err := m.startDisplay(startup)
		stop()
		cancel()
		if err != nil {
			return nil, err
		}
		m.closeDisplay = closeDisplay
		options = append(options, chromedp.Env(env...))
	}
	pool := browserWithOptions("", true, cap(m.slots), options...)
	pool.slot = m.slots
	pool.Base64Limit = m.Base64Limit
	m.headed = pool
	return pool, nil
}

func (m *browserModes) Close() {
	m.closeOnce.Do(func() {
		m.cancel()
		m.displayGate <- struct{}{}
		defer func() { <-m.displayGate }()
		m.legacy.Close()
		if m.headless != m.legacy {
			m.headless.Close()
		}
		if m.headed != nil {
			m.headed.Close()
		}
		if m.closeDisplay != nil {
			m.closeDisplay()
		}
	})
}
