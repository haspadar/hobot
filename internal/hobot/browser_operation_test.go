package hobot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

func browserFixtureOperation(t *testing.T, url string) Operation {
	t.Helper()
	operation, err := decodeOperation(strings.NewReader(`{"mode":"browser","request":{"url":"` + url + `"}}`))
	if err != nil {
		t.Fatal(err)
	}
	return operation
}

func TestBrowserOperationCancelledBeforeStart(t *testing.T) {
	browser := NewBrowserFetcher("/nonexistent/chromium", false)
	defer browser.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := browser.Fetch(ctx, browserFixtureOperation(t, "http://fixture.invalid"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
	if browser.browser != nil {
		t.Fatal("cancelled call allocated browser")
	}
}

func TestBrowserOperationCancellationIsolatesTabsAndNextRun(t *testing.T) {
	slowStarted, otherStarted, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/slow":
			close(slowStarted)
			<-r.Context().Done()
			return
		case "/other":
			close(otherStarted)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = io.WriteString(w, "<!doctype html><main>pear</main>")
	}))
	defer fixture.Close()
	browser := newBrowserFetcher(browserExecutable(t), false, 2)
	defer browser.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	slow, stopSlow := context.WithCancel(ctx)
	defer stopSlow()
	slowDone, otherDone := make(chan error, 1), make(chan error, 1)
	slowOperation := browserFixtureOperation(t, fixture.URL+"/slow")
	otherOperation := browserFixtureOperation(t, fixture.URL+"/other")
	go func() { _, err := browser.Fetch(slow, slowOperation); slowDone <- err }()
	select {
	case <-slowStarted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go func() {
		result, err := browser.Fetch(ctx, otherOperation)
		if err == nil && !strings.Contains(result.Body, "pear") {
			err = errors.New("other tab lost its document")
		}
		otherDone <- err
	}()
	select {
	case <-otherStarted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stopSlow()
	select {
	case err := <-slowDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel error=%v", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(release)
	select {
	case err := <-otherDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	result, err := browser.Fetch(ctx, browserFixtureOperation(t, fixture.URL+"/next"))
	if err != nil || !strings.Contains(result.Body, "pear") {
		t.Fatalf("next result=%+v error=%v", result, err)
	}
	contexts, err := cdp.Call(ctx, chromedp.FromContext(browser.browser).Browser, target.GetBrowserContexts, cdp.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	if len(contexts.BrowserContextIDs) != 0 {
		t.Fatalf("operation contexts remain: %v", contexts.BrowserContextIDs)
	}
}

func TestBrowserDiagnosticOperationCleansUpBeforeReturn(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<!doctype html><main>plum</main>")
	}))
	defer fixture.Close()
	browser := diagnosticWarmBrowser(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	for _, outcome := range []string{"success", "error", "cancel"} {
		t.Run(outcome, func(t *testing.T) {
			attempt, stopAttempt := context.WithCancel(ctx)
			defer stopAttempt()
			trace := &diagnosticTrace{}
			operation := browserFixtureOperation(t, fixture.URL)
			switch outcome {
			case "error":
				operation.Result = &ResultSelection{Type: "text", Selector: "["}
			case "cancel":
				trace.phaseChanged = func(phase string) {
					if phase == "extraction" {
						stopAttempt()
					}
				}
			}
			_, err := browser.Fetch(context.WithValue(attempt, diagnosticKey{}, trace), operation)
			if outcome == "success" && err != nil {
				t.Fatal(err)
			}
			if outcome != "success" && err == nil {
				t.Fatal("expected operation error")
			}
			// No caller-owned cleanup: the next tab must not inherit paused auto-attach.
			result, err := browser.Fetch(ctx, browserFixtureOperation(t, fixture.URL))
			if err != nil || !strings.Contains(result.Body, "plum") {
				t.Fatalf("next result=%+v error=%v", result, err)
			}
		})
	}
}

func TestBrowserOperationWaitsForWorkersAndCallbacks(t *testing.T) {
	browser := diagnosticWarmBrowser(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	operation := newBrowserOperation(ctx, browser.browser, "")
	defer operation.Close()
	workerStopped, releaseWorker, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	callbackStarted, releaseCallback := make(chan struct{}), make(chan struct{})
	stopWorker := sync.OnceFunc(func() { close(releaseWorker) })
	stopCallback := sync.OnceFunc(func() { close(releaseCallback) })
	defer stopWorker()
	defer stopCallback()
	go operation.callback(func(any) { close(callbackStarted); <-releaseCallback })(nil)
	select {
	case <-callbackStarted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	operation.Go(func() { <-operation.ctx.Done(); close(workerStopped); <-releaseWorker })
	go func() { operation.Close(); close(closed) }()
	select {
	case <-workerStopped:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-closed:
		t.Fatal("operation returned before its worker")
	default:
	}
	stopWorker()
	select {
	case <-closed:
		t.Fatal("operation returned before its callback")
	default:
	}
	stopCallback()
	select {
	case <-closed:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// A late listener callback may not mutate diagnostic state or start more work.
	called := false
	operation.callback(func(any) { called = true })(nil)
	operation.Go(func() { t.Error("worker started after cleanup") })
	if called {
		t.Fatal("callback ran after cleanup")
	}
}
