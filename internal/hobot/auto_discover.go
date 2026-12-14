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

// discoverySucceeded сообщает, отдал ли донор настоящее содержимое, а не отказ.
func discoverySucceeded(result Result, err error, contains string) bool {
	if err != nil {
		return false
	}
	if result.Status < 200 || result.Status >= 300 {
		return false
	}
	if discoveryRefused(result) {
		return false
	}
	body := discoveryBody(result)
	if len(body) == 0 {
		return false
	}
	return contains == "" || strings.Contains(body, contains)
}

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
	Attempts         []discoveryAttempt `json:"attempts"`
	Method           string             `json:"method,omitempty"`
	Operation        *Operation         `json:"operation,omitempty"`
	StopReason       string             `json:"stop_reason,omitempty"`
	proxyUnavailable bool
	URLRedacted      bool `json:"url_redacted,omitempty"`
}

func (r diagnosticRun) discover(ctx context.Context, target, contains string, defaults requestDefaults) discoveryReport {
	ctx, cancel := context.WithTimeout(ctx, r.budget)
	defer cancel()

	stages := []string{"plain", "tls_fingerprint", "plain+headers"}
	if r.solver != "" {
		stages = append(stages, "flaresolverr")
	}
	stages = append(stages, "browser")

	attempts := make([]discoveryAttempt, 0, len(stages))
	routeIndex := 0
	route := ""
	if len(r.discoveryRoutes) > 0 {
		route = r.discoveryRoutes[0]
	}
	for i := 0; i < len(stages); {
		method := stages[i]
		if route != "" && (method == "plain+headers" || method == "flaresolverr" || method == "browser" && r.routes.endpoints[route].User != nil) {
			i++
			continue
		}
		if reason := discoveryStop(ctx); reason != "" {
			return discoveryReport{Attempts: attempts, StopReason: reason}
		}
		if len(attempts) >= r.attempts {
			return discoveryReport{Attempts: attempts, StopReason: "attempt_limit"}
		}
		operation := Operation{Mode: "plain", Proxy: route, Request: &Request{URL: target}}
		transport := "plain"
		switch method {
		case "tls_fingerprint":
			operation.TLSFingerprint = "chrome_154"
		case "browser":
			transport = "browser"
			operation.Mode = "browser"
		case "flaresolverr":
			transport = "flaresolverr"
		}
		defaults.apply(&operation)
		if operation.Mode == "plain" {
			operation.Retry = optionalBool{set: true}
			operation.idleTimeoutSet = true
		}

		report := r.discoverStage(ctx, method, transport, operation, contains)
		attempts = append(attempts, report.Attempts...)
		report.Attempts = attempts
		if method == "plain" && report.proxyUnavailable {
			routeIndex++
			if routeIndex >= len(r.discoveryRoutes) {
				report.StopReason = "proxy_unavailable"
				return report
			}
			route = r.discoveryRoutes[routeIndex]
			continue
		}
		i++
		if report.Method != "" || report.StopReason != "" {
			return report
		}
	}
	return discoveryReport{Attempts: attempts, StopReason: "no_match"}
}

func (r diagnosticRun) discoverStage(ctx context.Context, method, transport string, operation Operation, contains string) (report discoveryReport) {
	item := discoveryAttempt{Method: method, Route: "direct", Outcome: "error"}
	if operation.Proxy != "" {
		item.Route = "proxy:" + operation.Proxy
	}
	if transport == "flaresolverr" {
		item.Route = "solver-owned"
	}
	defer func() { report.Attempts = []discoveryAttempt{item} }()
	trace := &diagnosticTrace{phase: "setup"}
	attempt, cancel := context.WithTimeout(context.WithValue(ctx, diagnosticKey{}, trace), operation.timeout())
	defer cancel()

	if method == "plain+headers" {
		headers, err := r.browser.captureDocumentHeaders(attempt, operation.Request.URL)
		if err != nil || len(headers) == 0 {
			item.Outcome = discoveryOutcome(Result{}, err, attempt, contains)
			if item.Outcome == "source_status" || item.Outcome == "error" {
				item.Outcome = "headers_unavailable"
			}
			return discoveryReport{StopReason: discoveryStop(ctx)}
		}
		operation.Request.Headers = headers
	}

	result, err := r.fetch(attempt, diagnosticCase{Transport: transport, Operation: operation}, trace)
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
	item.Outcome = discoveryOutcome(result, err, attempt, contains)
	if operation.Proxy != "" && item.SourceStatus == 0 && errors.Is(err, errDiagnosticProxyUnavailable) && attempt.Err() == nil {
		item.Outcome = "proxy_unavailable"
		return discoveryReport{proxyUnavailable: true}
	}
	switch {
	case refused || discoveryRefused(result):
		item.Outcome = "refusal"
		return discoveryReport{StopReason: "refusal"}
	case unsafe:
		item.Outcome = "unsafe_method_blocked"
		return discoveryReport{StopReason: "unsafe_method_blocked"}
	case childTarget:
		item.Outcome = "child_target_blocked"
		return discoveryReport{StopReason: "child_target_blocked"}
	}
	if reason := discoveryStop(ctx); reason != "" {
		return discoveryReport{StopReason: reason}
	}
	if attempt.Err() != nil || !discoverySucceeded(result, err, contains) {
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
	for i, item := range report.Attempts {
		status := "неизвестен"
		if item.SourceStatus != 0 {
			status = fmt.Sprint(item.SourceStatus)
		}
		if _, err := fmt.Fprintf(out, "%d. %s | %s | источник=%s | %s\n", i+1, item.Method, item.Route, status, discoveryOutcomeText(item.Outcome)); err != nil {
			return err
		}
	}
	if report.StopReason != "" {
		_, err := fmt.Fprintf(out, "Серия остановлена: %s (%s)\n", discoveryStopText(report.StopReason), report.StopReason)
		return err
	}
	if _, err := fmt.Fprintf(out, "Способ: %s\n", report.Method); err != nil || report.Operation == nil {
		return err
	}
	payload, err := json.MarshalIndent(report.Operation, "", "  ")
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Операция:\n%s\n", payload); err != nil {
		return err
	}
	if report.URLRedacted {
		_, err := fmt.Fprintln(out, "Query и фрагмент URL скрыты")
		return err
	}
	_, err = fmt.Fprintf(out, "Команда (hobot serve):\ncurl -sS http://127.0.0.1:3030/fetch -H 'Content-Type: application/json' -d '%s'\n", strings.ReplaceAll(string(payload), "'", `'\''`))
	return err
}
