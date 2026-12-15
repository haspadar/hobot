package hobot

import (
	"context"
	"errors"
	"github.com/chromedp/cdproto/fetch"
	"net/http"
	"strings"
	"sync"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// captureDocumentHeaders pauses the initial navigation before transmission and
// closes the tab without sending it.
func (f *BrowserFetcher) captureDocumentHeaders(ctx context.Context, rawURL string) (map[string]string, error) {
	select {
	case f.slot <- struct{}{}:
		defer func() { <-f.slot }()
	default:
		return nil, errBrowserBusy
	}
	browser, err := f.browserContext(ctx)
	if err != nil {
		return nil, err
	}
	tab, closeTab := chromedp.NewContext(browser, chromedp.WithNewBrowserContext(func(params *target.CreateBrowserContextParams) {
		params.ProxyServer = "direct://"
	}))
	defer closeTab()
	work, cancel := context.WithCancel(tab)
	if deadline, ok := ctx.Deadline(); ok {
		cancel()
		work, cancel = context.WithDeadline(tab, deadline)
	}
	defer cancel()
	stopCancellation := context.AfterFunc(ctx, cancel)
	defer stopCancellation()

	captured := make(chan *fetch.EventRequestPaused, 1)
	if err := chromedp.Listen(work, func(event any) {
		request, ok := event.(*fetch.EventRequestPaused)
		if !ok || request.ResourceType != network.ResourceTypeDocument || request.Request == nil {
			return
		}
		select {
		case captured <- request:
		default:
		}
	}); err != nil {
		return nil, err
	}
	if _, err := chromedp.Call(work, fetch.Enable, fetch.EnableParams{}); err != nil {
		return nil, err
	}
	// Page.navigate may wait for the intercepted request. Let cancellation
	// release the command without ever continuing that request.
	navigated := make(chan error, 1)
	var navigation sync.WaitGroup
	navigation.Go(func() {
		response, err := chromedp.Call(work, page.Navigate, page.NavigateParams{URL: rawURL})
		if err == nil && response.ErrorText != "" {
			err = errors.New("could not start navigation")
		}
		navigated <- err
	})
	var pending <-chan error = navigated
	defer func() {
		cancel()
		navigation.Wait()
	}()
	for {
		select {
		case request := <-captured:
			// A detached DevTools session can release a pause. Explicitly
			// abort the request before cancelling navigation or closing the tab.
			if _, err := chromedp.Call(work, fetch.FailRequest, fetch.FailRequestParams{
				RequestID: request.RequestID, ErrorReason: network.ErrorReasonAborted,
			}); err != nil {
				return nil, err
			}
			return portableHeaders(request.Request.Headers), nil
		case err := <-pending:
			pending = nil
			if err != nil {
				return nil, err
			}
		case <-work.Done():
			return nil, work.Err()
		}
	}
}

// Reuse only portable negotiation headers.
func portableHeaders(headers network.Headers) map[string]string {
	result := make(map[string]string)
	for name, value := range headers {
		if text, ok := value.(string); ok {
			switch name := http.CanonicalHeaderKey(name); name {
			case "Accept", "Accept-Language", "User-Agent":
				result[name] = text
			}
		}
	}
	return result
}

func (r *diagnosticRun) prepareHeaders(ctx context.Context, target string, defaults requestDefaults) (map[string]string, string) {
	if reason := discoveryStop(ctx); reason != "" {
		return nil, reason
	}
	capture := r.capture
	if capture == nil {
		capture = r.captureBrowserHeaders
	}
	var stop func()
	if r.terminal != nil {
		r.terminal.step(2, "Capture browser headers")
		stop = r.terminal.live(func() string {
			if r.terminal.verbosity == 0 {
				return "Capture headers"
			}
			return "Chromium  Preparing request headers"
		})
	}
	var op Operation
	defaults.apply(&op)
	work, cancel := context.WithTimeout(ctx, op.timeout())
	defer cancel()
	headers, err := capture(work, target)
	if stop != nil {
		stop()
	}
	if reason := discoveryStop(ctx); reason != "" {
		return nil, reason
	}
	ua := strings.ToLower(strings.TrimSpace(headers["User-Agent"]))
	if err != nil || work.Err() != nil || ua == "" || strings.Contains(ua, "headlesschrome") || strings.Contains(ua, "go-http-client") {
		return nil, "headers_unavailable"
	}
	if r.terminal != nil {
		r.terminal.headers(headers, len(r.display) > 0)
	}
	return headers, ""
}
