package hobot

import (
	"context"
	"fmt"
	"strings"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// captureDocumentHeaders navigates a headless browser to the URL and returns the
// portable request headers of the initial main-document navigation.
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
	tab, closeTab := chromedp.NewContext(browser)
	defer closeTab()
	work, cancel := context.WithCancel(tab)
	if deadline, ok := ctx.Deadline(); ok {
		cancel()
		work, cancel = context.WithDeadline(tab, deadline)
	}
	defer cancel()
	stopCancellation := context.AfterFunc(ctx, cancel)
	defer stopCancellation()

	if _, err := chromedp.Call(work, network.Enable, network.EnableParams{}); err != nil {
		return nil, err
	}
	frameTree, err := chromedp.Call(work, page.GetFrameTree, cdp.Empty{})
	if err != nil {
		return nil, err
	}
	mainFrame := frameTree.FrameTree.Frame.ID
	captured := make(chan network.Headers, 1)
	if err := chromedp.Listen(work, func(event any) {
		request, ok := event.(*network.EventRequestWillBeSent)
		if !ok || request.Type != network.ResourceTypeDocument || request.Request == nil || request.FrameID != mainFrame {
			return
		}
		select {
		case captured <- request.Request.Headers:
		default:
		}
	}); err != nil {
		return nil, err
	}
	// Send the navigation without waiting for the full load: the document request
	// fires early, and a challenge page may never reach its load event.
	if _, err := chromedp.Call(work, page.Navigate, page.NavigateParams{URL: rawURL}); err != nil {
		return nil, err
	}
	select {
	case headers := <-captured:
		return portableHeaders(headers), nil
	case <-work.Done():
		return nil, work.Err()
	}
}

// portableHeaders keeps the headers a plain client can reuse, dropping the
// session-specific, transport-managed and credential-bearing ones.
func portableHeaders(headers network.Headers) map[string]string {
	result := make(map[string]string)
	for name, value := range headers {
		lower := strings.ToLower(name)
		switch lower {
		case "host", "connection", "proxy-connection", "keep-alive", "content-length",
			"transfer-encoding", "accept-encoding", "te", "trailer", "upgrade",
			"cookie", "authorization", "proxy-authorization":
			continue
		}
		if strings.HasPrefix(lower, "sec-") {
			continue
		}
		result[name] = fmt.Sprint(value)
	}
	return result
}
