package hobot

import (
	"errors"
	"net/http"
	"net/url"
)

// validateCapabilities scans the whole operation before upstream I/O.
func (h *FetchHandler) validateCapabilities(o Operation) error {
	for _, request := range o.Requests {
		if request.Solver != "" && h.solvers[request.Solver] == nil {
			return errors.New("unknown or disabled solver alias")
		}
		if request.Cloudflare && h.solver == nil {
			return errors.New("cloudflare solver is unavailable")
		}
	}
	if o.Mode == "browser" && o.Proxy == "" && h.Browser == nil {
		return errors.New("browser transport is unavailable")
	}
	if o.Mode != "browser" && o.Proxy == "" && o.TLSFingerprint == "" && h.Plain == nil {
		return errors.New("plain transport is unavailable")
	}
	if o.TLSFingerprint != "" && h.fingerprints == nil {
		return errors.New("fingerprint transport is unavailable")
	}
	return nil
}

func (h *FetchHandler) reserveProxy(operation *Operation) (func(), error) {
	if err := h.validateCapabilities(*operation); err != nil {
		return nil, err
	}
	if operation.Proxies != nil || operation.Discover.enabled {
		names := h.fetchRouteNames(*operation)
		name, release := h.rotation.reserveSelected(operation.Mode, names, nil)
		if release == nil {
			return nil, errNoFreeProxy
		}
		operation.Proxy, operation.selectedRoute = name, true
		return release, nil
	}
	if pool := h.pools[operation.Proxy]; pool != nil {
		if operation.Mode == "browser" && !pool.browserCompatible {
			return nil, errors.New("browser proxy pool contains an endpoint with URL credentials")
		}
		operation.Proxy = pool.choose()
	}
	return h.rotation.reserve(operation)
}

func (h *FetchHandler) operationFetcher(operation Operation) (Fetcher, error) {
	if operation.Proxy == "" && operation.TLSFingerprint == "" {
		if operation.Mode == "browser" {
			return h.Browser, nil
		}
		return h.Plain, nil
	}
	name := operation.Proxy
	if name != "" && h.proxies[name] == nil {
		return nil, errors.New("unknown proxy or pool")
	}
	if operation.Mode == "browser" {
		if fetcher := h.browserProxies[name]; fetcher != nil {
			return fetcher, nil
		}
		return nil, errors.New("browser proxy does not support URL credentials")
	}
	if operation.TLSFingerprint != "" {
		transport, err := h.fingerprints.transport(operation.TLSFingerprint, h.routes.endpoints[name])
		if err != nil {
			return nil, &publicFetchError{"fingerprint transport initialization failed", err}
		}
		return assemblePlainExecutor(transport, h.base64Limit, h.solver, h.policy, name, h.routes.endpoints[name], h.solvers), nil
	}
	return h.proxies[name], nil
}

// assembleExecutors owns shared resources; its closer runs in reverse order.
func assembleExecutors(solver solverConfig, headed bool, hostConcurrency, plainBase64Limit int, circuit hostCircuitConfig, config proxyConfig, routes proxyRoutes) (*FetchHandler, func(), error) {
	defaultTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, nil, errors.New("HTTP transport cannot be cloned")
	}
	transport := defaultTransport.Clone()
	cleanup := []func(){transport.CloseIdleConnections}
	closeAll := func() {
		for i := len(cleanup) - 1; i >= 0; i-- {
			cleanup[i]()
		}
	}
	browserConcurrency := shippedConfiguration().Serve.BrowserConcurrency
	if config.BrowserConcurrency != nil {
		browserConcurrency = *config.BrowserConcurrency
	}
	browser := newBrowserModes(headed, browserConcurrency, config.browserBase64Limit)
	cleanup = append(cleanup, browser.Close)

	policy := &hostPolicy{hosts: make(map[string]*hostState), concurrency: hostConcurrency, circuit: circuit}
	fingerprints := newFingerprintPool()
	cleanup = append(cleanup, fingerprints.close)
	var pass *cachedPass
	if solver.baseURL != "" {
		solverImpl := newFlareSolverr(solver.baseURL, solver.timeout)
		pass = newCachedPass(newRetryingSolver(solverImpl, solver.attempts, solver.backoff))
	}
	named := make(map[string]*cachedPass)
	for _, entry := range solver.named {
		named[entry.Name] = newCachedPass(newRetryingSolver(newFlareSolverr(entry.URL, solver.timeout), solver.attempts, solver.backoff))
	}
	plain := assemblePlainExecutor(transport, plainBase64Limit, pass, policy, "", nil, named)
	handler := &FetchHandler{
		discovery:      config.discovery,
		discoverySlots: browser.slots,
		Plain:          plain,
		defaults:       config.requestDefaults,
		Browser:        hostLimitedFetcher{next: browser, policy: policy},
		routes:         routes,
		policy:         policy,
		base64Limit:    plainBase64Limit,
		fingerprints:   fingerprints,
		solver:         pass,
		solvers:        named,
	}
	handler.forbiddenRetries = shippedConfiguration().Serve.ForbiddenRetries
	if config.forbiddenRetries != nil {
		handler.forbiddenRetries = *config.forbiddenRetries
	}
	handler.rotation = newProxyRotation(routes)
	handler.pools = routes.pools
	handler.proxies = make(map[string]Fetcher, len(routes.endpoints))
	handler.browserProxies = make(map[string]Fetcher, len(routes.endpoints))
	if config.MaxConcurrency > 0 {
		handler.slots = make(chan struct{}, config.MaxConcurrency)
	}
	for name, endpoint := range routes.endpoints {
		proxyTransport := transport.Clone()
		proxyTransport.Proxy = http.ProxyURL(endpoint)
		cleanup = append(cleanup, proxyTransport.CloseIdleConnections)
		handler.proxies[name] = assemblePlainExecutor(proxyTransport, plainBase64Limit, pass, policy, name, endpoint, named)
		if endpoint.User == nil {
			proxy := endpoint.Scheme + "://" + endpoint.Host
			if endpoint.Scheme == "socks5h" {
				proxy = "socks5://" + endpoint.Host
			}
			handler.browserProxies[name] = hostLimitedFetcher{next: browserProxyFetcher{browser: browser, proxy: proxy}, policy: policy, route: name}
		}
	}
	return handler, closeAll, nil
}

func assemblePlainExecutor(transport http.RoundTripper, limit int, solver *cachedPass, policy *hostPolicy, route string, proxy *url.URL, registries ...map[string]*cachedPass) Fetcher {
	plain := &PlainFetcher{Transport: transport, Base64Limit: limit}
	inner := Fetcher(plain)
	if solver != nil || len(registries) > 0 {
		f := &cloudflaredFetcher{solver: solver, next: plain, proxy: proxy}
		if len(registries) > 0 {
			f.solvers = registries[0]
		}
		inner = f
	}
	return hostLimitedFetcher{next: retryFetcher{next: inner}, policy: policy, route: route}
}
