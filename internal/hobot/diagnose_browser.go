package hobot

import (
	"context"
	"net/http"
	"os/exec"
	"runtime"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// Diagnostic instrumentation is opt-in through context, never part of Operation.
func diagnosticBrowser(ctx context.Context) error {
	trace := diagnosticFrom(ctx)
	if trace == nil {
		return nil
	}
	if err := diagnosticBrowserTargets(ctx, trace); err != nil {
		return err
	}
	tree, err := chromedp.Call(ctx, page.GetFrameTree, cdp.Empty{})
	if err != nil {
		return err
	}
	mainFrame := tree.FrameTree.Frame.ID
	err = listenBrowserOperation(ctx, func(event any) {
		switch e := event.(type) {
		case *network.EventRequestWillBeSent:
			if e.FrameID == mainFrame && e.Type == network.ResourceTypeDocument && e.RedirectResponse != nil {
				result := browserResponse(e.RedirectResponse)
				trace.response(e.RedirectResponse.URL, result.Status, result.Headers)
			}
		case *network.EventResponseReceived:
			if e.FrameID == mainFrame && e.Type == network.ResourceTypeDocument {
				result := browserResponse(e.Response)
				trace.response(e.Response.URL, result.Status, result.Headers)
			}
		case *fetch.EventRequestPaused:
			// The operation waits for asynchronous CDP calls before returning.
			browserOperationFrom(ctx).Go(func() {
				allowed := safeDiagnosticMethod(e.Request.Method) || (trace.allowPageMethods && (e.Request.Method == http.MethodOptions || e.Request.Method == http.MethodPost))
				if !allowed || trace.unsafeMethodBlocked() {
					trace.mu.Lock()
					if !allowed {
						trace.unsafe = true
					}
					trace.mu.Unlock()
					_, _ = chromedp.Call(ctx, fetch.FailRequest, fetch.FailRequestParams{RequestID: e.RequestID, ErrorReason: network.ErrorReasonBlockedByClient})
				} else {
					_, _ = chromedp.Call(ctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: e.RequestID})
				}
			})
		}
	})
	if err != nil {
		return err
	}
	_, err = chromedp.Call(ctx, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*", RequestStage: fetch.RequestStageRequest}}})
	return err
}

func diagnosticBrowserPage(ctx context.Context, result Result) error {
	trace := diagnosticFrom(ctx)
	if trace == nil {
		return nil
	}
	diagnosticPhase(ctx, "challenge_check")
	page, err := readPage(ctx, result, ResultSelection{})
	if err != nil {
		return err
	}
	if trace.challenge(page.Body) {
		return errDiagnosticRefusal
	}
	if trace.unsafeMethodBlocked() {
		return errDiagnosticUnsafe
	}
	return nil
}

func diagnosticBrowserContext(work, caller context.Context) context.Context {
	if trace := diagnosticFrom(caller); trace != nil {
		return context.WithValue(work, diagnosticKey{}, trace)
	}
	return work
}

// Pause and close new targets before they execute JavaScript. A popup, worker or
// out-of-process frame cannot inherit the original target's Fetch guard.
func diagnosticBrowserTargets(ctx context.Context, trace *diagnosticTrace) error {
	browser := chromedp.FromContext(ctx).Browser
	existing, err := cdp.Call(ctx, browser, target.GetTargets, target.GetTargetsParams{})
	if err != nil {
		return err
	}
	allowed := map[target.ID]bool{}
	for _, info := range existing.TargetInfos {
		allowed[info.TargetID] = true
	}
	if err := listenBrowserProcess(ctx, func(event any) {
		attached, ok := event.(*target.EventAttachedToTarget)
		if !ok || allowed[attached.TargetInfo.TargetID] || diagnosticInternalBrowserUI(attached.TargetInfo) {
			return
		}
		trace.mu.Lock()
		trace.childTarget = true
		trace.mu.Unlock()
		browserOperationFrom(ctx).Go(func() {
			_, _ = cdp.Call(ctx, browser, target.CloseTarget, target.CloseTargetParams{TargetID: attached.TargetInfo.TargetID})
		})
	}); err != nil {
		return err
	}
	flatten := true
	// Register rollback before sending: cancellation can lose the reply after
	// Chromium has already enabled auto-attachment.
	browserOperationFrom(ctx).addCleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, _ = cdp.Call(cleanup, browser, target.SetAutoAttach, target.SetAutoAttachParams{AutoAttach: false, WaitForDebuggerOnStart: false, Flatten: &flatten})
	})
	if _, err := cdp.Call(ctx, browser, target.SetAutoAttach, target.SetAutoAttachParams{AutoAttach: true, WaitForDebuggerOnStart: true, Flatten: &flatten}); err != nil {
		return err
	}
	return nil
}

// Only this browser-owned UI is exempt; page and unknown target types stay guarded.
// Leave it paused rather than granting an extra target script execution.
func diagnosticInternalBrowserUI(info *target.Info) bool {
	return info.Type == "browser_ui" && info.URL == "chrome://omnibox-popup.top-chrome/omnibox_popup_aim.html"
}

func newDiagnosticBrowserFetcher(executable string) *BrowserFetcher {
	return diagnosticChromium(executable, false)
}

func diagnosticChromium(executable string, headed bool, env ...string) *BrowserFetcher {
	// Discovery needs the full browser. The default allocator also searches
	// for headless-only shells and distribution-specific launchers.
	if executable == "" && runtime.GOOS == "linux" {
		for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"} {
			if path, err := exec.LookPath(name); err == nil {
				executable = path
				break
			}
		}
	}
	browser := browserWithOptions(executable, headed, 1,
		chromedp.Env(env...),
		chromedp.Flag("start-minimized", headed && runtime.GOOS != "linux"),
		chromedp.Flag("disable-background-networking", true),
		chromedp.Flag("disable-component-update", true),
		chromedp.Flag("disable-domain-reliability", true),
		chromedp.Flag("disable-component-extensions-with-background-pages", true),
		chromedp.Flag("no-pings", true),
		chromedp.Flag("disable-features", "Translate,BlinkGenPropertyTrees,MediaRouter,OptimizationHints,OptimizationHintsFetching,AutofillServerCommunication,CertificateTransparencyComponentUpdater"))
	// CDP auto-attachment creates extra sessions that chromedp does not own.
	// Raw library logs must not disclose URLs/headers; the report owns errors.
	browser.quiet = true
	return browser
}
