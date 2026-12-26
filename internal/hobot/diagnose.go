package hobot

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"
)

type diagnosticRun struct {
	plainFetch       func(context.Context, Operation, *diagnosticTrace) (Result, error)
	httpOnly         bool
	dependencyErrors map[string]error
	observer         discoveryObserver
	headed           bool
	bothBrowsers     bool
	display          []string
	closeDisplay     func()
	capture          func(context.Context, string) (map[string]string, error)
	routes           proxyRoutes
	discoveryPolicy  diagnoseConfiguration
	browser          *BrowserFetcher
	solver           string
	solvers          []diagnosticSolver
	solverPass       bool
	budget           time.Duration
	fingerprints     *fingerprintPool
}

func (r diagnosticRun) fetch(ctx context.Context, c diagnosticCase, trace *diagnosticTrace) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	prepared, err := prepareOperation(c.Operation)
	if err != nil {
		return Result{}, err
	}
	o := prepared.operation
	var endpoint *url.URL
	if o.Proxy != "" {
		endpoint = r.routes.endpoints[o.Proxy]
		if endpoint == nil {
			return Result{}, errors.New("unknown diagnostic proxy")
		}
		if c.Transport == "browser" && endpoint.User != nil {
			return Result{}, errors.New("transport cannot honor diagnostic proxy")
		}
	}
	if c.Transport == "browser" {
		if o.BrowserMode == "headed" && !r.headed {
			env, closeDisplay, err := virtualDisplay(ctx)
			if err != nil {
				return Result{}, err
			}
			defer closeDisplay()
			r.browser = diagnosticChromium("", true, env...)
			defer r.browser.Close()
		}
		if endpoint := r.routes.endpoints[o.Proxy]; endpoint != nil {
			proxy := endpoint.Scheme + "://" + endpoint.Host
			if endpoint.Scheme == "socks5h" {
				proxy = "socks5://" + endpoint.Host
			}
			return r.browser.fetch(ctx, o, proxy)
		}
		return r.browser.fetch(ctx, o, "direct://")
	}
	if c.Transport == "flaresolverr" {
		if err := r.dependencyErrors[r.solver]; err != nil {
			return Result{}, err
		}
		return diagnosticSolverFetch(ctx, r.solver, o, trace, endpoint)
	}
	if c.Transport == "cloudflare" {
		if err := r.dependencyErrors[c.solverURL]; err != nil {
			return Result{}, err
		}
		if c.solverURL == "" {
			return Result{}, errors.New("solver is unavailable")
		}
		return r.sourceFetch(ctx, o, trace, c.solverURL, endpoint)
	}
	if r.plainFetch != nil {
		return r.plainFetch(ctx, o, trace)
	}
	return r.sourceFetch(ctx, o, trace, "", endpoint)
}

func (r diagnosticRun) sourceFetch(ctx context.Context, o Operation, trace *diagnosticTrace, solverURL string, proxy *url.URL) (Result, error) {
	defaultTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return Result{}, errors.New("default HTTP transport unavailable")
	}
	transport := defaultTransport.Clone()
	// Ordinary HTTP inherits the same environment proxy selector as /fetch.
	// Solver requests must share direct egress with the solver.
	if solverURL != "" {
		transport.Proxy = nil
	}
	defer transport.CloseIdleConnections()
	if proxy != nil {
		transport.Proxy = http.ProxyURL(proxy)
		transport.DialContext = diagnosticProxyDial(proxy)
	}
	var next http.RoundTripper = transport
	if o.TLSFingerprint != "" {
		fingerprint, err := r.fingerprints.transport(o.TLSFingerprint, proxy)
		if err != nil {
			return Result{}, err
		}
		next = fingerprint
	}
	if solverURL != "" {
		return r.fetchWithSolver(ctx, o, trace, solverURL, next, proxy)
	}
	return (&PlainFetcher{Transport: next, trace: trace}).Fetch(ctx, o)
}

// Discovery limits each call independently of the serving configuration.
const discoverySolverCallTimeout = 20 * time.Second

func (r diagnosticRun) solverRetryPolicy() (attempts int, backoff time.Duration) {
	attempts = max(1, r.discoveryPolicy.SolverAttempts)
	if attempts > 1 {
		backoff = shippedConfiguration().Serve.SolverBackoff.Duration
	}
	return attempts, backoff
}

// Keep the solve and the selected source transport inside one cancellable row.
func (r diagnosticRun) fetchWithSolver(ctx context.Context, o Operation, trace *diagnosticTrace, solverURL string, transport http.RoundTripper, proxy *url.URL) (Result, error) {
	attempts, backoff := r.solverRetryPolicy()
	solver := newRetryingSolver(newFlareSolverr(solverURL, discoverySolverCallTimeout), attempts, backoff)
	solver.onAttempt = func(attempt, total int) { r.observe(discoverySolverAttempt{attempt: attempt, total: total}) }
	solver.onResult = func(attempt int, err error) {
		result := "OK"
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			result = "Timeout"
		case errors.Is(err, context.Canceled):
			result = "Cancelled"
		case err != nil:
			result = "Failed"
		}
		r.observe(discoverySolverResult{attempt: attempt, result: result})
	}
	cancelSource := func() {}
	defer func() { cancelSource() }()
	plain := PlainFetcher{Transport: transport, trace: trace}
	plain.doRequest = func(client *http.Client, req *http.Request, protected bool) (*http.Response, error) {
		if !protected {
			return client.Do(req)
		}
		pass, err := solver.Solve(req.Context(), req.URL.String(), proxy)
		if err != nil {
			return nil, err
		}
		source, cancel := context.WithTimeout(req.Context(), o.timeout())
		cancelSource = cancel
		req = req.WithContext(source)
		req.Header.Set("Cookie", pass.Cookie)
		req.Header.Set("User-Agent", pass.UserAgent)
		return client.Do(req)
	}
	return plain.Fetch(ctx, o)
}

func diagnosticPublicOperation(o Operation) Operation {
	o = o.wireOperation()
	if o.Request != nil {
		request := *o.Request
		request.URL = diagnosticURL(request.URL)
		o.Request = &request
	}
	o.Steps = append([]Step(nil), o.Steps...)
	for i, s := range o.Steps {
		if s.WaitForResponse != nil {
			match := *s.WaitForResponse
			match.URL = diagnosticURL(match.URL)
			o.Steps[i].WaitForResponse = &match
		}
	}
	return o
}
