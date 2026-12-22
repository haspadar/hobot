package hobot

import (
	"context"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

type browserOperationKey struct{}

// browserOperation owns one isolated tab. The shared process belongs to
// BrowserFetcher. Listener contexts descend from ctx; workers must use Go.
type browserOperation struct {
	ctx        context.Context
	cancel     context.CancelFunc
	closeTab   context.CancelFunc
	stopCaller func() bool
	once       sync.Once
	mu         sync.Mutex
	closing    bool
	workers    sync.WaitGroup
	cleanups   []func()
}

func newBrowserOperation(caller, browser context.Context, proxy string) *browserOperation {
	tab, closeTab := chromedp.NewContext(browser, chromedp.WithNewBrowserContext(func(params *target.CreateBrowserContextParams) {
		if proxy != "" {
			params.ProxyServer = proxy
			params.ProxyBypassList = "<-loopback>"
		}
	}))
	var work context.Context
	var cancel context.CancelFunc
	if deadline, ok := caller.Deadline(); ok {
		work, cancel = context.WithDeadline(tab, deadline)
	} else {
		work, cancel = context.WithCancel(tab)
	}
	operation := &browserOperation{cancel: cancel, closeTab: closeTab}
	operation.stopCaller = context.AfterFunc(caller, cancel)
	// AfterFunc is asynchronous; an already cancelled caller must never open a tab.
	if caller.Err() != nil {
		cancel()
	}
	if lease, ok := caller.Value(retryLeaseKey{}).(hostLease); ok {
		work = context.WithValue(work, retryLeaseKey{}, lease)
	}
	if admission, ok := caller.Value(forbiddenBodyKey{}).(func() bool); ok {
		work = context.WithValue(work, forbiddenBodyKey{}, admission)
	}
	work = diagnosticBrowserContext(work, caller)
	operation.ctx = context.WithValue(work, browserOperationKey{}, operation)
	return operation
}

func browserOperationFrom(ctx context.Context) *browserOperation {
	operation, _ := ctx.Value(browserOperationKey{}).(*browserOperation)
	return operation
}

// Go rejects work after shutdown begins, including racing listener callbacks.
func (o *browserOperation) Go(work func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closing {
		return
	}
	o.workers.Go(work)
}

func (o *browserOperation) addCleanup(cleanup func()) {
	o.cleanups = append(o.cleanups, cleanup)
}

func (o *browserOperation) Close() {
	o.once.Do(func() {
		o.mu.Lock()
		o.closing = true
		o.mu.Unlock()
		o.stopCaller()
		// Close the target before detaching interception, even after caller timeout.
		// Byte mode also checks this explicitly as part of its completion contract.
		if tab := chromedp.FromContext(o.ctx); tab.Target != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(o.ctx), time.Second)
			_, _ = cdp.Call(cleanup, tab.Browser, target.CloseTarget, target.CloseTargetParams{TargetID: tab.Target.TargetID})
			cancel()
		}
		o.cancel()
		o.workers.Wait()
		for i := len(o.cleanups) - 1; i >= 0; i-- {
			o.cleanups[i]()
		}
		o.closeTab()
	})
}

// Listener callbacks are synchronous CDP work, but still belong to the operation.
// Closing waits for a callback already in progress and rejects any later callback.
func (o *browserOperation) callback(observe func(any)) func(any) {
	return func(event any) {
		o.mu.Lock()
		if o.closing {
			o.mu.Unlock()
			return
		}
		o.workers.Add(1)
		o.mu.Unlock()
		defer o.workers.Done()
		observe(event)
	}
}

func listenBrowserOperation(ctx context.Context, observe func(any)) error {
	if operation := browserOperationFrom(ctx); operation != nil {
		observe = operation.callback(observe)
	}
	return chromedp.Listen(ctx, observe)
}

func listenBrowserProcess(ctx context.Context, observe func(any)) error {
	if operation := browserOperationFrom(ctx); operation != nil {
		observe = operation.callback(observe)
	}
	return chromedp.ListenBrowser(ctx, observe)
}
