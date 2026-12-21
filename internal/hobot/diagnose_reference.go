package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func diagnosticSolverFetch(ctx context.Context, endpoint string, o Operation, trace *diagnosticTrace, proxy *url.URL) (Result, error) {
	diagnosticPhase(ctx, "solver")
	endpoint, err := resolveSolverEndpoint(ctx, endpoint)
	if err != nil {
		return Result{}, err
	}
	timeout := o.timeout()
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < timeout {
		timeout = time.Until(deadline)
	}
	proxyPayload, err := newSolverProxy(proxy)
	if err != nil {
		return Result{}, err
	}
	data, err := json.Marshal(solverRequest{Cmd: "request.get", URL: o.Requests[0].URL, MaxTimeout: max(1, int(timeout/time.Millisecond)), Proxy: proxyPayload})
	if err != nil {
		return Result{}, err
	}
	request, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(endpoint, "/")+"/v1", bytes.NewReader(data))
	if err != nil {
		return Result{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	applySolverProxyHeaders(request, proxyPayload)
	defaultTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return Result{}, errors.New("default HTTP transport unavailable")
	}
	transport := defaultTransport.Clone()
	transport.Proxy = nil
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != 200 {
		return Result{}, fmt.Errorf("solver returned HTTP %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxSolverResponse+1))
	if err != nil || len(raw) > maxSolverResponse {
		return Result{}, errors.New("solver response exceeds the limit or could not be read")
	}
	var answer struct {
		Status   string `json:"status"`
		Solution struct {
			Status    int               `json:"status"`
			URL       string            `json:"url"`
			Response  string            `json:"response"`
			UserAgent string            `json:"userAgent"`
			Headers   map[string]string `json:"headers"`
		} `json:"solution"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil || answer.Status != "ok" || answer.Solution.Status < 200 || answer.Solution.Status > 599 {
		return Result{}, errors.New("invalid solver response")
	}
	headers := make(http.Header)
	for name, value := range answer.Solution.Headers {
		headers.Set(name, value)
	}
	trace.response(o.Requests[0].URL, answer.Solution.Status, headers)
	trace.challenge(answer.Solution.Response)
	if answer.Solution.URL != "" && !diagnosticLoopback(answer.Solution.URL) {
		return Result{}, errors.New("solver returned an external final URL for the control fixture")
	}
	// The solver's actual UA is deliberately not reused or exported. It may return
	// cookies and a rendered document rather than the original response bytes.
	return Result{Status: answer.Solution.Status, Headers: headers, Body: answer.Solution.Response}, nil
}
