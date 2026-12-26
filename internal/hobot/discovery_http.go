package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"time"
)

type discoveryRequest struct {
	URL        string  `json:"url"`
	Transport  string  `json:"transport"`
	ProxyLimit *int    `json:"proxy_limit"`
	Contains   *string `json:"contains"`
	Matches    *string `json:"matches"`
}

type discoveryResponse struct {
	Proxies []string `json:"proxies"`
	Direct  bool     `json:"direct"`
}

func decodeDiscovery(body io.Reader) (discoveryRequest, discoveryContentChecks, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			return discoveryRequest{}, nil, err
		}
		return discoveryRequest{}, nil, errors.New("cannot read discovery request")
	}
	invalid := errors.New("invalid discovery JSON object or field type")
	if checkConfigurationJSON(data, reflect.TypeFor[discoveryRequest]()) != nil {
		return discoveryRequest{}, nil, invalid
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var request discoveryRequest
	if decoder.Decode(&request) != nil {
		return discoveryRequest{}, nil, invalid
	}
	if !validURL(request.URL) || sensitiveDiagnosticURL(request.URL) {
		return discoveryRequest{}, nil, errors.New("discovery URL requires an http(s) address without credentials or sensitive parameters")
	}
	// An explicitly empty transport is not the omitted default.
	fields, err := retryObjectFields(data)
	if err != nil {
		return discoveryRequest{}, nil, invalid
	}
	if _, set := fields["transport"]; set && request.Transport != "http" {
		return discoveryRequest{}, nil, errors.New("transport must be http")
	}
	if request.ProxyLimit != nil && (*request.ProxyLimit < 0 || *request.ProxyLimit > maxDiagnosticProxies) {
		return discoveryRequest{}, nil, errors.New("proxy_limit must be 0..256")
	}
	var checks discoveryContentChecks
	for _, field := range []struct {
		name  string
		value *string
	}{{"contains", request.Contains}, {"matches", request.Matches}} {
		if field.value != nil {
			checks = append(checks, discoveryContentCheck{flag: "--" + field.name, index: 1, value: *field.value})
		}
	}
	if err := checks.validate(); err != nil {
		return discoveryRequest{}, nil, err
	}
	return request, checks, nil
}

func (h *FetchHandler) serveDiscovery(w http.ResponseWriter, r *http.Request) {
	request, checks, err := decodeDiscovery(http.MaxBytesReader(w, r.Body, maxInput))
	if err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			writeError(w, http.StatusRequestEntityTooLarge, "request too large")
		} else {
			writeError(w, http.StatusBadRequest, err.Error())
		}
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
	policy := shippedConfiguration().Diagnose
	if h.discovery != nil {
		policy = *h.discovery
	}
	if request.ProxyLimit != nil {
		policy.ProxyLimit = request.ProxyLimit
	}
	defaults := shippedConfiguration().RequestDefaults
	if h.defaults != nil {
		defaults = *h.defaults
	}
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(policy.Budget.Duration + 5*time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		writeError(w, http.StatusInternalServerError, "cannot set discovery response deadline")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), policy.Budget.Duration)
	defer cancel()
	run := diagnosticRun{httpOnly: true, routes: h.routes, discoveryPolicy: policy, budget: policy.Budget.Duration}
	var failure error
	var routeFailure error
	run.capture = func(ctx context.Context, target string) (map[string]string, error) {
		headers, err := h.captureDiscoveryHeaders(ctx, target)
		if err != nil {
			failure = err
		}
		return headers, err
	}
	run.plainFetch = func(ctx context.Context, operation Operation, trace *diagnosticTrace) (Result, error) {
		release, err := h.rotation.reserve(&operation)
		if err != nil {
			failure = err
			return Result{}, err
		}
		if release != nil {
			defer release()
		}
		fetcher := serviceDiagnosticFetcher{run: run, trace: trace}
		result, err := (hostLimitedFetcher{next: fetcher, policy: h.policy, route: operation.Proxy}).Fetch(ctx, operation)
		// Incomplete upstream refusals remain completed nonmatches, as in /fetch.
		if err != nil && (result.Status < 400 || result.BodyError == nil) && !errors.Is(err, errDiagnosticRefusal) {
			if errors.Is(err, errHostBusy) || errors.Is(err, errCircuitOpen) {
				failure = err
			} else {
				routeFailure = err
			}
		}
		return result, err
	}
	report := run.discover(ctx, request.URL, checks, defaults)
	if ctx.Err() != nil {
		failure = ctx.Err()
	}
	response, completed := discoveryHTTPResults(report)
	if failure == nil && !completed {
		failure = routeFailure
	}
	if failure != nil {
		writeError(w, fetchErrorStatus(ctx, failure), safeFetchError(failure).Error())
		return
	}
	if report.StopReason != "" && report.StopReason != "no_match" {
		status := http.StatusBadGateway
		if report.StopReason == "budget" {
			status = http.StatusGatewayTimeout
		}
		if report.StopReason == "proxy_unavailable" {
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, "discovery could not complete")
		return
	}
	writeJSON(w, response)
}

func discoveryHTTPResults(report discoveryReport) (discoveryResponse, bool) {
	response := discoveryResponse{Proxies: []string{}}
	seen := make(map[string]bool)
	completed := false
	for _, attempt := range report.Attempts {
		if attempt.Superseded {
			continue
		}
		switch attempt.Outcome {
		case "success", "content_mismatch", "source_status", "empty_body", "refusal":
			completed = true
		}
		if attempt.Outcome != "success" {
			continue
		}
		if attempt.Route == "direct" {
			response.Direct = true
			continue
		}
		name := strings.TrimPrefix(attempt.Route, "proxy:")
		if validRouteName(name) && !seen[name] {
			response.Proxies = append(response.Proxies, name)
			seen[name] = true
		}
	}
	return response, completed
}

func (h *FetchHandler) captureDiscoveryHeaders(ctx context.Context, target string) (map[string]string, error) {
	if h.discoverySlots != nil {
		select {
		case h.discoverySlots <- struct{}{}:
			defer func() { <-h.discoverySlots }()
		default:
			return nil, errBrowserBusy
		}
	}
	if h.discoveryCapture != nil {
		return h.discoveryCapture(ctx, target)
	}
	run := diagnosticRun{}
	headers, err := run.captureBrowserHeaders(ctx, target)
	if run.closeDisplay != nil {
		run.closeDisplay()
	}
	return headers, err
}

// serviceDiagnosticFetcher retains diagnostic instrumentation while sharing
// host admission and proxy occupancy with ordinary service operations.
type serviceDiagnosticFetcher struct {
	run   diagnosticRun
	trace *diagnosticTrace
}

func (f serviceDiagnosticFetcher) Fetch(ctx context.Context, operation Operation) (Result, error) {
	return f.run.sourceFetch(ctx, operation, f.trace, "", f.run.routes.endpoints[operation.Proxy])
}
