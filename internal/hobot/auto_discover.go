package hobot

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func discoveryBody(result Result) string {
	if result.BodyEncoding == "base64" {
		decoded, err := base64.StdEncoding.DecodeString(result.Body)
		if err != nil {
			return ""
		}
		return string(decoded)
	}
	return result.Body
}

func discoveryRefused(result Result) bool {
	return result.Status == http.StatusUnauthorized || result.Status == http.StatusForbidden ||
		strings.EqualFold(strings.TrimSpace(result.Headers.Get("Cf-Mitigated")), "challenge") ||
		challengeBody(discoveryBody(result))
}

// challengeBody опознаёт частые страницы-заглушки Cloudflare и подобных защит.
func challengeBody(body string) bool {
	body = strings.ToLower(body)
	for _, marker := range []string{"_cf_chl_opt", "attention required", "just a moment"} {
		if strings.Contains(body, marker) {
			return true
		}
	}
	return false
}

type discoveryReport struct {
	UnavailableProxies []string           `json:"unavailable_proxies,omitempty"`
	Attempts           []discoveryAttempt `json:"attempts"`
	Method             string             `json:"method,omitempty"`
	Operation          *Operation         `json:"operation,omitempty"`
	StopReason         string             `json:"stop_reason,omitempty"`
	proxyUnavailable   bool
	URLRedacted        bool `json:"url_redacted,omitempty"`
}

func (r diagnosticRun) discover(ctx context.Context, target string, checks discoveryContentChecks, defaults requestDefaults) discoveryReport {
	ctx, cancel := context.WithTimeout(ctx, r.budget)
	defer cancel()

	routes, unavailable := r.availableRoutes(ctx)
	if reason := discoveryStop(ctx); reason != "" {
		return discoveryReport{Attempts: []discoveryAttempt{}, StopReason: reason}
	}
	if len(routes) == 0 {
		return discoveryReport{Attempts: []discoveryAttempt{}, UnavailableProxies: unavailable, StopReason: "proxy_unavailable"}
	}
	headers, reason := r.prepareHeaders(ctx, target, defaults)
	if r.closeDisplay != nil {
		defer r.closeDisplay()
	}
	if reason != "" {
		return discoveryReport{Attempts: []discoveryAttempt{}, UnavailableProxies: unavailable, StopReason: reason}
	}
	if r.browser == nil {
		r.browser = diagnosticChromium("", true, r.display...)
		defer r.browser.Close()
	}
	report := r.discoverRoutes(ctx, target, checks, defaults, routes, headers)
	report.UnavailableProxies = unavailable
	return report
}

func (r diagnosticRun) discoverRoutes(ctx context.Context, target string, checks discoveryContentChecks, defaults requestDefaults, routes []string, headers map[string]string) discoveryReport {
	stages := []string{"plain", "tls_fingerprint"}
	if r.solverPass && len(r.solvers) > 0 {
		stages = append(stages, "cloudflare")
	} else if r.solver != "" {
		stages = append(stages, "flaresolverr")
	}
	stages = append(stages, "browser")

	attempts := make([]discoveryAttempt, 0, len(stages))
	dead := make(map[string]bool)
	for _, method := range stages {
		// Do not escalate a direct fallback when the entire proxy set is offline.
		if method != "plain" && r.discoveryPolicy.ProxyLimit != nil && routes[len(routes)-1] == "" && len(dead) == len(routes)-1 {
			break
		}
		for _, route := range routes {
			if dead[route] || !r.routeSupports(route, method) {
				continue
			}
			// The cloudflare pass tries every configured solver in order and
			// stops at the first solved pass.
			if method == "cloudflare" {
				for _, solver := range r.solvers {
					if reason := discoveryStop(ctx); reason != "" {
						return discoveryReport{Attempts: attempts, StopReason: reason}
					}
					transport, operation := discoveryOperation(method, route, target)
					defaults.apply(&operation)
					operation.Request.Headers = headers
					operation.Retry = optionalBool{set: true}
					operation.idleTimeoutSet = true
					report := r.discoverStage(ctx, method, transport, operation, checks, solver)
					attempts = append(attempts, report.Attempts...)
					if report.proxyUnavailable {
						dead[route] = true
						break
					}
					if report.Method != "" || report.StopReason != "" {
						report.Attempts = attempts
						return report
					}
				}
				continue
			}
			if reason := discoveryStop(ctx); reason != "" {
				return discoveryReport{Attempts: attempts, StopReason: reason}
			}
			transport, operation := discoveryOperation(method, route, target)
			defaults.apply(&operation)
			if transport != "flaresolverr" {
				operation.Request.Headers = headers
			}
			if operation.Mode == "plain" {
				operation.Retry = optionalBool{set: true}
				operation.idleTimeoutSet = true
			}
			report := r.discoverStage(ctx, method, transport, operation, checks, diagnosticSolver{})
			attempts = append(attempts, report.Attempts...)
			if report.proxyUnavailable {
				dead[route] = true
				continue
			}
			if report.Method != "" || report.StopReason != "" {
				report.Attempts = attempts
				return report
			}
		}
	}
	// Every selected proxy failed to connect and no direct route was permitted:
	// report the proxy outage specifically instead of a generic no_match.
	if len(routes) > 0 && len(dead) == len(routes) {
		return discoveryReport{Attempts: attempts, StopReason: "proxy_unavailable"}
	}
	return discoveryReport{Attempts: attempts, StopReason: "no_match"}
}

// discoveryOperation builds the transport and Operation for one ladder rung.
func discoveryOperation(method, route, target string) (transport string, operation Operation) {
	operation = Operation{Mode: "plain", Proxy: route, Request: &Request{URL: target}}
	transport = "plain"
	switch method {
	case "tls_fingerprint":
		operation.TLSFingerprint = "chrome_154"
	case "browser":
		transport = "browser"
		operation.Mode = "browser"
	case "flaresolverr":
		transport = "flaresolverr"
	case "cloudflare":
		transport = "cloudflare"
		operation.Request.Cloudflare = true
	}
	return transport, operation
}

// solverName is the label recorded for a solver attempt: the configured name,
// or a stable placeholder for a single --flare-solverr override.
func solverName(solver diagnosticSolver) string {
	if solver.Name != "" {
		return solver.Name
	}
	return "flag"
}

// routeSupports reports whether a discovery method can honor the selected route.
// The solver reference runs a direct browser context and is
// only valid on a direct route; a credentialed proxy cannot be honored by Chromium.
func (r diagnosticRun) routeSupports(route, method string) bool {
	if route == "" {
		return true
	}
	endpoint := r.routes.endpoints[route]
	if endpoint == nil {
		return false
	}
	switch method {
	case "flaresolverr", "cloudflare":
		return false
	case "browser":
		return endpoint.User == nil
	default:
		return true
	}
}

func (r diagnosticRun) discoverStage(ctx context.Context, method, transport string, operation Operation, checks discoveryContentChecks, solver diagnosticSolver) (report discoveryReport) {
	item := discoveryAttempt{Method: method, Route: "direct", Outcome: "error"}
	if operation.Proxy != "" {
		item.Route = "proxy:" + operation.Proxy
	}
	if transport == "flaresolverr" {
		item.Route = "solver-owned"
	}
	if transport == "cloudflare" {
		item.Route = "solver:" + solverName(solver)
	}
	defer func() { report.Attempts = []discoveryAttempt{item} }()
	trace := &diagnosticTrace{phase: "setup", allowPagePOST: transport == "browser"}
	if r.terminal != nil {
		finish := r.terminal.attempt(item, trace)
		defer func() { finish(item) }()
	}
	attempt, cancel := context.WithTimeout(context.WithValue(ctx, diagnosticKey{}, trace), operation.timeout())
	defer cancel()

	result, err := r.fetch(attempt, diagnosticCase{Transport: transport, Operation: operation, solverURL: solver.URL}, trace)
	if trace.browserCleanup != nil {
		trace.browserCleanup()
	}
	trace.mu.Lock()
	refused, unsafe, childTarget := trace.refused, trace.unsafe, trace.childTarget
	item.SourceStatus = trace.status
	trace.mu.Unlock()
	if item.SourceStatus == 0 {
		item.SourceStatus = result.Status
	}
	item.Outcome = discoveryOutcome(result, err, attempt)
	if operation.Proxy != "" && item.SourceStatus == 0 && errors.Is(err, errDiagnosticProxyUnavailable) && attempt.Err() == nil {
		item.Outcome = "proxy_unavailable"
		return discoveryReport{proxyUnavailable: true}
	}
	switch {
	case refused || discoveryRefused(result):
		item.Outcome = "refusal"
		return discoveryReport{}
	case unsafe:
		item.Outcome = "unsafe_method_blocked"
		return discoveryReport{StopReason: discoveryStop(ctx)}
	case childTarget:
		item.Outcome = "child_target_blocked"
		return discoveryReport{StopReason: discoveryStop(ctx)}
	}
	if reason := discoveryStop(ctx); reason != "" {
		return discoveryReport{StopReason: reason}
	}
	if item.Outcome == "success" {
		item.ContentCheckFailed = checks.firstFailure(discoveryBody(result))
		if item.ContentCheckFailed != "" {
			item.Outcome = "content_mismatch"
		}
	}
	if attempt.Err() != nil || item.Outcome != "success" {
		return discoveryReport{}
	}
	if transport == "flaresolverr" {
		return discoveryReport{Method: method}
	}
	public := diagnosticPublicOperation(operation)
	return discoveryReport{Method: method, Operation: &public, URLRedacted: public.Request.URL != operation.Request.URL}
}

func discoveryStop(ctx context.Context) string {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "budget"
	case ctx.Err() != nil:
		return "cancelled"
	default:
		return ""
	}
}

func writeDiscoveryReport(out io.Writer, report discoveryReport, asJSON bool) error {
	if asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	}
	if len(report.UnavailableProxies) > 0 {
		if _, err := fmt.Fprintf(out, "Unavailable proxies: %s\n", strings.Join(report.UnavailableProxies, ", ")); err != nil {
			return err
		}
	}
	for i, item := range report.Attempts {
		status := "unknown"
		if item.SourceStatus != 0 {
			status = fmt.Sprint(item.SourceStatus)
		}
		if _, err := fmt.Fprintf(out, "%d. %s | %s | source=%s | %s\n", i+1, item.Method, item.Route, status, discoveryAttemptText(item)); err != nil {
			return err
		}
	}
	if report.StopReason != "" {
		_, err := fmt.Fprintf(out, "Series stopped: %s (%s)\n", discoveryStopText(report.StopReason), report.StopReason)
		return err
	}
	if _, err := fmt.Fprintf(out, "Method: %s\n", report.Method); err != nil || report.Operation == nil {
		return err
	}
	payload, err := json.MarshalIndent(report.Operation, "", "  ")
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Operation:\n%s\n", payload); err != nil {
		return err
	}
	if report.URLRedacted {
		_, err := fmt.Fprintln(out, "URL query and fragment hidden")
		return err
	}
	_, err = fmt.Fprintf(out, "Command (hobot serve):\ncurl -sS http://127.0.0.1:3030/fetch -H 'Content-Type: application/json' -d '%s'\n", strings.ReplaceAll(string(payload), "'", `'\''`))
	return err
}
