package hobot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"time"
)

type FetchHandler struct {
	selectionCache   fetchDiscoveryCache
	forbiddenRetries int
	defaults         *requestDefaults
	Plain            Fetcher
	Browser          Fetcher

	proxies        map[string]Fetcher
	browserProxies map[string]Fetcher
	pools          map[string]*proxyPool
	rotation       *proxyRotation
	slots          chan struct{}

	routes           proxyRoutes
	policy           *hostPolicy
	base64Limit      int
	fingerprints     *fingerprintPool
	discovery        *diagnoseConfiguration
	discoveryCapture func(context.Context, string) (map[string]string, error)
	discoverySlots   chan struct{}
	solver           *cachedPass
	solvers          map[string]*cachedPass
}

func (h *FetchHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path != "/fetch" && r.URL.Path != "/extract" && r.URL.Path != "/discover" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "application/json required")
		return
	}

	if r.URL.Path == "/discover" {
		h.serveDiscovery(w, r)
		return
	}

	if r.URL.Path == "/extract" {
		h.serveExtraction(w, r)
		return
	}

	operation, err := decodeOperationWithDefaults(http.MaxBytesReader(w, r.Body, maxInput), h.defaults)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "request too large")
		} else {
			writeError(w, http.StatusBadRequest, publicValidationMessage(err))
		}
		return
	}

	if err := h.validateFetchRoutes(operation); err != nil {
		writeError(w, http.StatusBadRequest, publicValidationMessage(err))
		return
	}

	if h.slots != nil {
		select {
		case h.slots <- struct{}{}:
			defer func() { <-h.slots }()
		default:
			writeError(w, http.StatusServiceUnavailable, "operation concurrency limit reached")
			return
		}
	}

	requestContext := r.Context()
	if operation.Discover.enabled && operation.OverallTimeoutMS > 0 {
		var overallCancel context.CancelFunc
		requestContext, overallCancel = context.WithTimeout(requestContext, operation.timeout())
		defer overallCancel()
	}
	fetchBudget := operation.timeout()
	if operation.Discover.enabled {
		var err error
		fetchBudget, err = h.selectDiscoveredRoutes(w, requestContext, &operation)
		if err != nil {
			writeError(w, fetchErrorStatus(requestContext, err), safeFetchError(err).Error())
			return
		}
	}
	if operation.OverallTimeoutMS > 0 || operation.Discover.enabled {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(fetchBudget + 5*time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			writeError(w, http.StatusInternalServerError, "cannot set operation response deadline")
			return
		}
	}
	ctx, cancel := context.WithTimeout(requestContext, fetchBudget)
	defer cancel()
	route := operation.Proxy
	release, err := h.reserveProxy(&operation)
	if errors.Is(err, errNoFreeProxy) {
		writeError(w, http.StatusServiceUnavailable, errNoFreeProxy.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, publicValidationMessage(err))
		return
	}
	if release != nil {
		defer release()
	}
	fetcher, err := h.operationFetcher(operation)
	if err != nil {
		writeError(w, http.StatusBadRequest, publicValidationMessage(err))
		return
	}
	result, err := h.fetchForbidden(ctx, operation, route, fetcher)
	if err != nil && (result.BodyError == nil || ctx.Err() != nil) {
		writeError(w, fetchErrorStatus(ctx, err), safeFetchError(err).Error())
		return
	}
	if result.BodyError != nil {
		bodyError := *result.BodyError
		bodyError.Message = "incomplete upstream body"
		if err != nil {
			bodyError.Message = safeFetchError(err).Error()
		}
		result.BodyError = &bodyError
	}
	if result.Results != nil {
		writeJSON(w, struct {
			Status  int                        `json:"status"`
			Headers http.Header                `json:"headers"`
			Results map[string]json.RawMessage `json:"results"`
		}{result.Status, result.Headers, result.Results})
		return
	}
	writeJSON(w, result)
}

func decodeOperation(body io.Reader) (Operation, error) {
	return decodeOperationWithDefaults(body, nil)
}

func decodeOperationWithDefaults(body io.Reader, defaults *requestDefaults) (Operation, error) {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	var operation Operation
	if err := decoder.Decode(&operation); err != nil {
		return Operation{}, fmt.Errorf("invalid JSON document: %w", err)
	}
	var extra any
	switch err := decoder.Decode(&extra); {
	case err == nil:
		return Operation{}, errors.New("expected one JSON document")
	case !errors.Is(err, io.EOF):
		return Operation{}, fmt.Errorf("invalid JSON document: %w", err)
	}
	if defaults != nil {
		defaults.apply(&operation)
	}
	prepared, err := prepareOperation(operation)
	if err != nil {
		return Operation{}, err
	}
	return prepared.operation, nil
}

func fetchErrorStatus(ctx context.Context, err error) int {
	switch {
	case errors.Is(err, errBrowserBusy), errors.Is(err, errHostBusy), errors.Is(err, errCircuitOpen), errors.Is(err, errSolverBusy), errors.Is(err, errNoFreeProxy), errors.Is(err, errNoDiscoveredProxy), errors.Is(err, errDiscoveryCacheBusy):
		return http.StatusServiceUnavailable
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded), errors.Is(err, errUpstreamIdleTimeout):
		return http.StatusGatewayTimeout
	default:
		return http.StatusBadGateway
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.WriteHeader(status)
	writeJSON(w, struct {
		Error string `json:"error"`
	}{message})
}

func writeJSON(w http.ResponseWriter, value any) {
	// A disconnected client cannot receive a second response.
	_ = json.NewEncoder(w).Encode(value)
}

type solverConfig struct {
	named    []diagnosticSolver
	baseURL  string
	timeout  time.Duration
	attempts int
	backoff  time.Duration
}

func serve(ctx context.Context, address string, solver solverConfig, headed, allowWildcard bool, hostConcurrency, plainBase64Limit int, circuit hostCircuitConfig, config proxyConfig) error {
	routes, err := config.routes()
	if err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || (ip.IsUnspecified() && !allowWildcard)) {
		return errors.New("addr must name a loopback or explicit trusted interface IP")
	}
	handler, closeExecutors, err := assembleExecutors(solver, headed, hostConcurrency, plainBase64Limit, circuit, config, routes)
	if err != nil {
		return err
	}
	defer closeExecutors()
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      305 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return errors.Join(err, server.Close())
		}
		if err := <-stopped; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
