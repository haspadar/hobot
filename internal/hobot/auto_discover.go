package hobot

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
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

// challengeBody recognizes common challenge pages.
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
	OperationTemplate  *Operation         `json:"operation_template,omitempty"`
	StopReason         string             `json:"stop_reason,omitempty"`
	confirmedTarget    string
	proxyCount         int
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
	if r.browser == nil && !r.httpOnly {
		r.browser = diagnosticChromium("", r.headed, r.display...)
		defer r.browser.Close()
	}
	report := r.discoverRoutes(ctx, target, checks, defaults, routes, headers)
	report.UnavailableProxies = unavailable
	return report
}

func (r diagnosticRun) discoverRoutes(ctx context.Context, target string, checks discoveryContentChecks, defaults requestDefaults, routes []string, headers map[string]string) discoveryReport {
	type stage struct {
		method string
		solver diagnosticSolver
	}
	stages := []stage{{method: "plain"}, {method: "tls_fingerprint"}}
	if r.solverPass {
		for _, method := range []string{"cloudflare", "cloudflare_tls"} {
			for _, solver := range r.solvers {
				stages = append(stages, stage{method: method, solver: solver})
			}
		}
	} else if r.solver != "" {
		stages = append(stages, stage{method: "flaresolverr"})
	}
	if !r.headed {
		stages = append(stages, stage{method: "browser"})
	}
	if r.headed || r.bothBrowsers {
		stages = append(stages, stage{method: "browser_headed"})
	}
	if r.httpOnly {
		stages = stages[:1]
	}
	report := discoveryReport{Attempts: make([]discoveryAttempt, 0, len(stages))}
	attemptTargets := []string{}
	dead := make(map[string]bool)
	seen := make(map[string]bool)
	key := func(target, method, route, solver string) string {
		return target + "\n" + method + "\n" + route + "\n" + solver
	}
	total := 0
	for _, candidate := range stages {
		for _, route := range routes {
			if r.routeSupports(route, candidate.method) {
				total++
			}
		}
	}
	r.observe(discoveryPlan{total: total})
	for stageIndex := 0; stageIndex < len(stages); stageIndex++ {
		stage := stages[stageIndex]
		for _, route := range routes {
			if reason := discoveryStop(ctx); reason != "" {
				report.StopReason = reason
				return report
			}
			if dead[route] || !r.routeSupports(route, stage.method) {
				continue
			}
			candidateKey := key(target, stage.method, route, stage.solver.Name)
			if seen[candidateKey] {
				continue
			}
			seen[candidateKey] = true
			transport, operation := discoveryOperation(stage.method, route, target)
			defaults.apply(&operation)
			if operation.Mode == "plain" && transport != "flaresolverr" {
				operation.Request.Headers = headers
			}
			if operation.Mode == "plain" {
				operation.Retry = optionalBool{set: true}
				operation.idleTimeoutSet = true
			}
			result := r.discoverStage(ctx, stage.method, transport, operation, checks, stage.solver)
			report.Attempts = append(report.Attempts, result.Attempts...)
			checked := target
			if result.confirmedTarget != "" {
				checked = result.confirmedTarget
			}
			for range result.Attempts {
				attemptTargets = append(attemptTargets, checked)
			}
			if result.proxyUnavailable {
				dead[route] = true
				for _, pending := range stages[stageIndex+1:] {
					if r.routeSupports(route, pending.method) {
						total--
					}
				}
				r.observe(discoveryPlan{total: total})
			}
			if report.Method == "" && result.Method != "" {
				report.Method, report.Operation = result.Method, result.Operation
			}
			report.URLRedacted = report.URLRedacted || result.URLRedacted
			report.StopReason = result.StopReason
			if reason := discoveryStop(ctx); reason != "" {
				report.StopReason = reason
			}
			if report.StopReason != "" {
				return report
			}
			if next := result.confirmedTarget; next != "" && next != target {
				seen[key(next, stage.method, route, stage.solver.Name)] = true
				target = next
				report.Method, report.Operation = "", nil
				for i := range report.Attempts {
					item := &report.Attempts[i]
					if attemptTargets[i] != target {
						item.Superseded = true
						item.Operation = nil
						item.Command = ""
					} else if item.Outcome == "success" && report.Method == "" {
						report.Method, report.Operation = item.Method, item.Operation
					}
				}
				r.observe(discoveryTargetChanged{attempts: report.Attempts})
				total = len(report.Attempts)
				for _, pending := range stages {
					for _, pendingRoute := range routes {
						if !dead[pendingRoute] && r.routeSupports(pendingRoute, pending.method) && !seen[key(target, pending.method, pendingRoute, pending.solver.Name)] {
							total++
						}
					}
				}
				r.observe(discoveryPlan{total: total})
				stageIndex = -1
				break
			}
		}
	}
	if report.Method == "" {
		report.StopReason = "no_match"
		if len(routes) > 0 && len(dead) == len(routes) {
			report.StopReason = "proxy_unavailable"
		}
	}
	return report
}

// discoveryOperation builds the transport and Operation for one ladder rung.
func discoveryOperation(method, route, target string) (transport string, operation Operation) {
	operation = Operation{Mode: "plain", Proxy: route, directRoute: route == "", Request: &Request{URL: target}}
	transport = "plain"
	switch method {
	case "tls_fingerprint":
		operation.TLSFingerprint = "chrome_154"
	case "browser", "browser_headed":
		transport = "browser"
		operation.Mode = "browser"
		operation.BrowserMode = "headless"
		if method == "browser_headed" {
			operation.BrowserMode = "headed"
		}
	case "flaresolverr":
		transport = "flaresolverr"
	case "cloudflare", "cloudflare_tls":
		transport = "cloudflare"
		if method == "cloudflare_tls" {
			operation.TLSFingerprint = "chrome_154"
		}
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
// A credentialed proxy cannot be honored by Chromium; solvers accept credentials
// through their own proxy mechanism.
func (r diagnosticRun) routeSupports(route, method string) bool {
	if route == "" {
		return true
	}
	endpoint := r.routes.endpoints[route]
	if endpoint == nil {
		return false
	}
	switch method {
	case "browser", "browser_headed":
		return endpoint.User == nil
	default:
		return true
	}
}

func (r diagnosticRun) discoverStage(ctx context.Context, method, transport string, operation Operation, checks discoveryContentChecks, solver diagnosticSolver) (report discoveryReport) {
	var trace *diagnosticTrace
	confirmedTarget := ""
	item := discoveryAttempt{Method: method, Route: "direct", Outcome: "error"}
	if operation.Proxy != "" {
		item.Route = "proxy:" + operation.Proxy
	}
	if transport == "flaresolverr" {
		if item.Route == "direct" {
			item.Route = "solver-owned"
		} else {
			item.Route += " solver-owned"
		}
	}
	if transport == "cloudflare" {
		solverRoute := "solver:" + solverName(solver)
		if item.Route == "direct" {
			item.Route = solverRoute
		} else {
			item.Route += " " + solverRoute
		}
		operation.Request.Cloudflare = false
		operation.Request.Solver = solverName(solver)
	}
	defer func() {
		if item.FinalURL != "" {
			report.confirmedTarget = confirmedTarget
		}
		report.Attempts = []discoveryAttempt{item}
	}()
	trace = &diagnosticTrace{phase: "setup", allowPageMethods: transport == "browser", phaseChanged: func(phase string) { r.observe(discoveryPhase{phase: phase}) }}
	defer func() { r.observe(discoveryAttemptFinished{item: item}) }()
	attempt, cancel := context.WithTimeout(context.WithValue(ctx, diagnosticKey{}, trace), r.discoveryAttemptTimeout(transport, operation))
	defer cancel()

	row, skip := context.WithCancelCause(attempt)
	defer skip(nil)
	var rowMu sync.Mutex
	finished := false
	r.observe(discoveryAttemptStarted{item: item, trace: trace, skip: func() {
		rowMu.Lock()
		defer rowMu.Unlock()
		if !finished {
			skip(errDiscoverySkipped)
		}
	}})
	result, err := r.fetch(row, diagnosticCase{Transport: transport, Operation: operation, solverURL: solver.URL}, trace)
	rowMu.Lock()
	finished = true
	skipped := errors.Is(context.Cause(row), errDiscoverySkipped)
	rowMu.Unlock()
	if skipped && ctx.Err() == nil {
		item.Outcome = "skipped"
		return discoveryReport{}
	}
	trace.mu.Lock()
	refused, unsafe, childTarget := trace.refused, trace.unsafe, trace.childTarget
	item.SourceStatus = trace.status
	if len(trace.hops) > 1 {
		item.Hops = append([]diagnosticHop(nil), trace.hops...)
		item.InitialURL = diagnosticURL(operation.Request.URL)
	}
	finalURL := trace.finalURL
	trace.mu.Unlock()
	if err == nil && len(item.Hops) > 1 && validURL(finalURL) && item.SourceStatus >= 200 && item.SourceStatus < 600 && hasHTTPRedirect(item.Hops) {
		confirmedTarget = finalURL
		item.FinalURL = diagnosticURL(finalURL)
		original, _ := url.Parse(operation.Request.URL)
		final, _ := url.Parse(finalURL)
		if !sameOrigin(original, final) {
			operation.Request.Headers = nil
		}
		operation.Request.URL = finalURL
	}
	if item.SourceStatus == 0 {
		item.SourceStatus = result.Status
	}
	item.Outcome = discoveryOutcome(result, err, attempt)
	if operation.Proxy != "" && item.SourceStatus == 0 && errors.Is(err, errDiagnosticProxyUnavailable) && attempt.Err() == nil {
		item.Outcome = "proxy_unavailable"
		return discoveryReport{proxyUnavailable: true}
	}
	switch {
	case unsafe:
		item.Outcome = "unsafe_method_blocked"
		return discoveryReport{StopReason: "unsafe_method_blocked"}
	case childTarget:
		item.Outcome = "child_target_blocked"
		return discoveryReport{StopReason: discoveryStop(ctx)}
	case refused || discoveryRefused(result):
		item.Outcome = "refusal"
		return discoveryReport{}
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
	public := discoveryPublicOperation(operation)
	if transport == "cloudflare" {
		timeout := min(300000, int(r.discoveryAttemptTimeout(transport, operation)/time.Millisecond))
		if timeout != operation.TimeoutMS {
			public.TimeoutMS = timeout
		}
	}
	item.Operation = &public
	redacted := public.Request.URL != operation.Request.URL
	if !redacted {
		payload, err := json.Marshal(public)
		if err != nil {
			item.Outcome = "error"
			return discoveryReport{}
		}
		item.Command = "curl -sS http://127.0.0.1:3030/fetch -H 'Content-Type: application/json' -d '" + strings.ReplaceAll(string(payload), "'", `'\''`) + "'"
	}
	return discoveryReport{Method: method, Operation: &public, URLRedacted: redacted}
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
		if _, err := fmt.Fprintf(out, "URL: %s\n", item.InitialURL); err != nil {
			return err
		}
		for _, hop := range item.Hops {
			if _, err := fmt.Fprintf(out, "  %d %s\n", hop.Status, hop.URL); err != nil {
				return err
			}
		}
		if item.FinalURL != "" {
			if _, err := fmt.Fprintf(out, "Final URL: %s\n", item.FinalURL); err != nil {
				return err
			}
		}
		status := "unknown"
		if item.SourceStatus != 0 {
			status = fmt.Sprint(item.SourceStatus)
		}
		if _, err := fmt.Fprintf(out, "%d. %s | %s | source=%s | %s\n", i+1, item.Method, item.Route, status, discoveryAttemptText(item)); err != nil {
			return err
		}
	}
	for _, item := range report.Attempts {
		if item.Command != "" {
			if _, err := fmt.Fprintf(out, "Command (hobot serve, %s | %s):\n%s\n", item.Method, item.Route, item.Command); err != nil {
				return err
			}
		}
	}
	if report.URLRedacted {
		if _, err := fmt.Fprintln(out, "URL query and fragment hidden"); err != nil {
			return err
		}
	}
	if report.StopReason != "" {
		_, err := fmt.Fprintf(out, "Series stopped: %s (%s)\n", discoveryStopDescription(report), report.StopReason)
		return err
	}
	return nil
}

// Solver work precedes the source exchange and has independently bounded retries.
func (r diagnosticRun) discoveryAttemptTimeout(transport string, operation Operation) time.Duration {
	timeout := operation.timeout()
	if transport == "cloudflare" {
		attempts, backoff := r.solverRetryPolicy()
		timeout += time.Duration(attempts)*discoverySolverCallTimeout + time.Duration(attempts-1)*backoff
	}
	return timeout
}

func hasHTTPRedirect(hops []diagnosticHop) bool {
	for _, hop := range hops[:len(hops)-1] {
		if hop.Status == 301 || hop.Status == 302 || hop.Status == 303 || hop.Status == 307 || hop.Status == 308 {
			return true
		}
	}
	return false
}
