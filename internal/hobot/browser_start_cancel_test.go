package hobot

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/chromedp/chromedp"
)

// Cancel while starting but before a browser process owns the allocation token.
type cancellingBrowserAllocator struct{ cancel context.CancelFunc }

func (a cancellingBrowserAllocator) Allocate(ctx context.Context, _ ...chromedp.BrowserOption) (*chromedp.Browser, error) {
	a.cancel()
	<-ctx.Done()
	synctest.Wait()
	return nil, ctx.Err()
}
func (cancellingBrowserAllocator) Wait() {}

func TestBrowserStartupCancellationBeforeAllocation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		browser := NewBrowserFetcher("", false)
		defer browser.Close()
		chromedp.FromContext(browser.allocator).Allocator = cancellingBrowserAllocator{cancel: cancel}
		if err := browser.start(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("error=%v", err)
		}
	})
}
