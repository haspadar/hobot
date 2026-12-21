package hobot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
)

// cloudflaredFetcher decorates individual HTTP exchanges, retaining the plain
// fetcher's shared cookie jar and result extraction for the whole operation.
type cloudflaredFetcher struct {
	solver  *cachedPass
	solvers map[string]*cachedPass
	next    *PlainFetcher
	proxy   *url.URL
}

func (f *cloudflaredFetcher) Fetch(ctx context.Context, o Operation) (Result, error) {
	plain := *f.next
	// Without an explicit proxy route, solver-protected requests bypass the
	// environment proxy so the pass and the source request share direct egress.
	// With an explicit route, both already use the same proxy transport.
	plain.directClearance = f.proxy == nil
	plain.doRequest = f.doRequest
	return plain.Fetch(ctx, o)
}

func (f *cloudflaredFetcher) doRequest(client *http.Client, req *http.Request, protected bool) (*http.Response, error) {
	if !protected {
		return client.Do(req)
	}
	selected := f.solver
	if name, _ := req.Context().Value(solverSelectionKey{}).(string); name != "" {
		selected = f.solvers[name]
	}
	if selected == nil {
		return nil, errors.New("solver is unavailable")
	}
	pass, err := selected.Solve(req.Context(), req.URL.String(), f.proxy)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", pass.Cookie)
	req.Header.Set("User-Agent", pass.UserAgent)
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	cleared := *client
	cleared.Transport = &passTransport{next: transport, origin: req.URL, failed: func() { selected.forget(req.URL.String(), f.proxy) }}
	return cleared.Do(req.WithContext(context.WithValue(req.Context(), clearanceRouteKey{}, true)))
}

type passTransport struct {
	next   http.RoundTripper
	origin *url.URL
	failed func()
}

func (t *passTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	response, err := t.next.RoundTrip(req)
	if !sameOrigin(t.origin, req.URL) {
		return response, err
	}
	if networkFailed(err) || (response != nil && responseFactsFor(Result{Status: response.StatusCode, Headers: response.Header}, nil).invalidatesPass()) {
		t.failed()
	}
	if err == nil {
		response.Body = &passBody{ReadCloser: response.Body, failed: t.failed}
	}
	return response, err
}

// Only errors from network I/O reach this boundary. JSON decoding and body
// limits run afterwards and cannot invalidate a successfully accepted pass.
func networkFailed(err error) bool {
	return err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled)
}

type passBody struct {
	io.ReadCloser
	failed func()
}

func (b *passBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if networkFailed(err) {
		b.failed()
	}
	return n, err
}

// Route below the plain wrappers so idle guards, retry and tracing remain active.
// Redirect requests inherit the context of the protected exchange.
type clearanceRouteKey struct{}

type clearanceRoute struct {
	ordinary, direct http.RoundTripper
}

func (t clearanceRoute) RoundTrip(req *http.Request) (*http.Response, error) {
	if protected, _ := req.Context().Value(clearanceRouteKey{}).(bool); protected {
		return t.direct.RoundTrip(req)
	}
	return t.ordinary.RoundTrip(req)
}
