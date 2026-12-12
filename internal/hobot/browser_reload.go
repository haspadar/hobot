package hobot

import (
	"context"
	"errors"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// A loader ID does not change when history.replaceState changes the path.
// Compare the URL and start reload in one synchronous renderer action so a
// hashchange task cannot replace the route between the check and the reload.
func reloadInitialDocument(address string) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		tree, err := cdp.Call(ctx, target, page.GetFrameTree, cdp.Empty{})
		if err != nil {
			return err
		}
		world, err := cdp.Call(ctx, target, page.CreateIsolatedWorld, page.CreateIsolatedWorldParams{FrameID: tree.FrameTree.Frame.ID})
		if err != nil {
			return err
		}
		// Pin the call to this document's isolated context. Page scripts must not
		// replace URL or other globals used by the guard; a destroyed context fails.
		reloaded, err := chromedp.CallFunctionOn[bool](`function(address) {
   if (location.href !== new URL(address).href) return false;
   location.reload();
   return true;
  }`, func(p *runtime.CallFunctionOnParams) {
			p.ExecutionContextID = world.ExecutionContextID
		}, address)(ctx, target)
		if err != nil {
			return err
		}
		if !reloaded {
			return errors.New("initial navigation changed URL before retry")
		}
		return nil
	})
}
