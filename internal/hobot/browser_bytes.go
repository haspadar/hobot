package hobot

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	cdpio "github.com/chromedp/cdproto/io"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

var errBrowserByteEventsFull = errors.New("browser response event buffer is full")

type browserByteCapture struct {
	body    []byte
	encoded bool
	err     error
}

// Capture the original main request chain, never a renderer subresource. A
// successful network completion is required even if interception returned bytes.
func browseBytes(ctx context.Context, url string, limit int) (result Result, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(context.Canceled)
	defer func() {
		if cause := context.Cause(ctx); errors.Is(cause, errBrowserByteEventsFull) {
			result = Result{}
			err = cause
		}
	}()
	tree, err := chromedp.Call(ctx, page.GetFrameTree, cdp.Empty{})
	if err != nil {
		return Result{}, err
	}
	mainFrame := tree.FrameTree.Frame.ID
	events := make(chan any, 128)
	if err := listenBrowserOperation(ctx, browserByteEventSink(events, cancel)); err != nil {
		return Result{}, err
	}

	if _, err := chromedp.Call(ctx, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true}); err != nil {
		return Result{}, err
	}
	if _, err := chromedp.Call(ctx, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{{URLPattern: "*", RequestStage: fetch.RequestStageRequest}}}); err != nil {
		return Result{}, err
	}
	operation := browserOperationFrom(ctx)
	var paused fetch.RequestID
	defer func() {
		if cleanupErr := stopBrowserByteNavigation(ctx, paused); cleanupErr != nil && err == nil {
			result = Result{}
			err = cleanupErr
		}
	}()
	navigated := make(chan error, 1)
	operation.Go(func() {
		reply, err := chromedp.Call(ctx, page.Navigate, page.NavigateParams{URL: url})
		if err == nil && reply.ErrorText != "" {
			err = fmt.Errorf("browser GET failed: %s", reply.ErrorText)
		}
		navigated <- err
	})
	capture := make(chan browserByteCapture, 1)
	var active, redirect fetch.RequestID
	var id network.RequestID
	var body []byte
	started := false
	capturedBody := false
	retiring := false
	for {
		select {
		case <-ctx.Done():
			return Result{}, context.Cause(ctx)
		case err := <-navigated:
			navigated = nil
			if err != nil {
				return Result{}, err
			}
		case captured := <-capture:
			if captured.err != nil {
				return Result{}, fmt.Errorf("browser response bytes are unavailable: %w", captured.err)
			}
			if !captured.encoded {
				return Result{}, errors.New("browser response bytes are unavailable")
			}
			if len(captured.body) > limit {
				return Result{}, fmt.Errorf("response exceeds %d bytes", limit)
			}
			body = captured.body
			capturedBody = true
			if _, err := chromedp.Call(ctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: active}); err != nil {
				return Result{}, err
			}
			paused = ""
		case event := <-events:
			switch response := event.(type) {
			case *fetch.EventRequestPaused:
				// StopLoading invalidates queued interception IDs. Do not release any
				// request while the old document is being discarded.
				if retiring {
					continue
				}
				if response.ResponseStatusCode == 0 && response.ResponseErrorReason == "" {
					primary := response.FrameID == mainFrame && response.ResourceType == network.ResourceTypeDocument && response.Request.Method == http.MethodGet
					allowed := primary && (!started || (redirect != "" && response.RedirectedRequestID == redirect))
					if !allowed {
						if _, err := chromedp.Call(ctx, fetch.FailRequest, fetch.FailRequestParams{RequestID: response.RequestID, ErrorReason: network.ErrorReasonBlockedByClient}); err != nil {
							return Result{}, err
						}
						continue
					}
					started = true
					active = response.RequestID
					redirect = ""
					id = response.NetworkID
					paused = active
					intercept := true
					if _, err := chromedp.Call(ctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: active, InterceptResponse: &intercept}); err != nil {
						return Result{}, err
					}
					paused = ""
					continue
				}
				if response.RequestID != active || response.FrameID != mainFrame {
					return Result{}, errors.New("browser response does not belong to the initial main request chain")
				}
				paused = active
				result = pausedBrowserResponse(response)
				classify, _ := ctx.Value(forbiddenBodyKey{}).(func() bool)
				if result.Status == http.StatusForbidden && !headerPresent(result.Headers, "Cf-Mitigated") &&
					!headerPresent(result.Headers, "Retry-After") && sameUpstreamHost(Request{URL: url}, result, nil) && classify != nil && classify() {
					result.initialForbidden = ordinaryByteRefusal(ctx, active, result, min(limit, maxOutput))
				}
				if response.ResponseErrorReason != "" {
					return Result{}, fmt.Errorf("browser GET failed: %s", response.ResponseErrorReason)
				}
				if browserByteRedirect(result) {
					redirect = active
					if _, err := chromedp.Call(ctx, fetch.ContinueRequest, fetch.ContinueRequestParams{RequestID: active}); err != nil {
						return Result{}, err
					}
					paused = ""
					continue
				}
				if result.Status < 200 || result.Status >= 300 || len(result.Headers.Values("Cf-Mitigated")) != 0 {
					return result, nil
				}
				if emptyResponseStatus(result.Status) {
					result.BodyEncoding = "base64"
					return result, nil
				}
				if result.Headers.Get("Content-Encoding") == "" {
					if length, err := strconv.ParseInt(result.Headers.Get("Content-Length"), 10, 64); err == nil && length > int64(limit) {
						return Result{}, fmt.Errorf("response exceeds %d bytes", limit)
					}
				}
				if id == "" || response.NetworkID != id {
					return Result{}, errors.New("browser response bytes are unavailable")
				}
				// Body capture must not stop request denials or fill the event queue.
				requestID := active
				operation.Go(func() {
					reply, err := chromedp.Call(ctx, fetch.GetResponseBody, fetch.GetResponseBodyParams{RequestID: requestID})
					capture <- browserByteCapture{body: reply.Body, encoded: reply.Base64encoded, err: err}
				})
			case *network.EventLoadingFailed:
				if id != "" && response.RequestID == id {
					return Result{}, fmt.Errorf("browser GET failed: %s", response.ErrorText)
				}
			case *page.EventFrameNavigated:
				if retiring && response.Frame.ID == mainFrame && response.Frame.URL == "about:blank" {
					result.Body = base64.StdEncoding.EncodeToString(body)
					result.BodyEncoding = "base64"
					return result, nil
				}
			case *network.EventLoadingFinished:
				if id != "" && response.RequestID == id {
					if !capturedBody {
						return Result{}, errors.New("browser response completed before byte capture")
					}
					// Retire the document while interception is still active. Closing a tab
					// directly can detach CDP and release pending renderer requests.
					if _, err := chromedp.Call(ctx, page.StopLoading, cdp.Empty{}); err != nil {
						return Result{}, err
					}
					blank, err := chromedp.Call(ctx, page.Navigate, page.NavigateParams{URL: "about:blank"})
					if err != nil {
						return Result{}, err
					}
					if blank.ErrorText != "" {
						return Result{}, fmt.Errorf("retire browser document: %s", blank.ErrorText)
					}
					// Navigate can return before the old renderer has gone. Continue
					// holding subrequests until the blank document commits.
					retiring = true
				}
			}
		}
	}
}

func stopBrowserByteNavigation(ctx context.Context, paused fetch.RequestID) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	var abortErr error
	if paused != "" {
		_, abortErr = chromedp.Call(cleanup, fetch.FailRequest, fetch.FailRequestParams{RequestID: paused, ErrorReason: network.ErrorReasonAborted})
	}
	// Close the owned target through the browser before cancelling/detaching its
	// CDP session. Detach alone can release queued intercepted requests.
	tab := chromedp.FromContext(ctx)
	_, closeErr := cdp.Call(cleanup, tab.Browser, target.CloseTarget, target.CloseTargetParams{TargetID: tab.Target.TargetID})
	if err := errors.Join(abortErr, closeErr); err != nil {
		return fmt.Errorf("stop browser byte navigation: %w", err)
	}
	return nil
}

func pausedBrowserResponse(response *fetch.EventRequestPaused) Result {
	headers := make(http.Header)
	for _, header := range response.ResponseHeaders {
		headers.Add(header.Name, header.Value)
	}
	return Result{Status: int(response.ResponseStatusCode), Headers: headers, upstreamURL: response.Request.URL}
}

func browserByteRedirect(result Result) bool {
	if len(result.Headers.Values("Cf-Mitigated")) != 0 || result.Headers.Get("Location") == "" {
		return false
	}
	switch result.Status {
	case 301, 302, 303, 307, 308:
		return true
	default:
		return false
	}
}

func browserByteEventSink(events chan<- any, cancel context.CancelCauseFunc) func(any) {
	return func(event any) {
		switch event.(type) {
		case *page.EventFrameNavigated, *fetch.EventRequestPaused, *network.EventLoadingFinished, *network.EventLoadingFailed:
			// Blocking a CDP listener would block command replies. Cleanup closes the
			// owned target before detaching, even when this bounded queue overflows.
			select {
			case events <- event:
			default:
				cancel(errBrowserByteEventsFull)
			}
		}
	}
}

// Refusal output remains metadata-only. Unknown or oversized bodies cannot
// establish ordinary refusal safety and therefore never enable route replay.
func ordinaryByteRefusal(ctx context.Context, id fetch.RequestID, result Result, limit int) (ordinary bool) {
	length, err := strconv.ParseInt(result.Headers.Get("Content-Length"), 10, 64)
	if err != nil || length < 0 || length > int64(limit) || headerPresent(result.Headers, "Transfer-Encoding") {
		return false
	}
	if length == 0 {
		return true
	}
	stream, err := chromedp.Call(ctx, fetch.TakeResponseBodyAsStream, fetch.TakeResponseBodyAsStreamParams{RequestID: id})
	if err != nil {
		return false
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		if _, closeErr := chromedp.Call(cleanup, cdpio.Close, cdpio.CloseParams{Handle: stream.Stream}); closeErr != nil {
			ordinary = false
		}
	}()
	var body []byte
	for len(body) <= limit {
		chunk, readErr := chromedp.Call(ctx, cdpio.Read, cdpio.ReadParams{Handle: stream.Stream, Size: int64(min(64<<10, limit+1-len(body)))})
		if readErr != nil {
			return false
		}
		body = append(body, chunk.Data...)
		if len(body) > limit {
			return false
		}
		if chunk.EOF {
			return int64(len(body)) == length && !challengeBody(string(body))
		}
		if len(chunk.Data) == 0 {
			return false
		}
	}
	return false
}
