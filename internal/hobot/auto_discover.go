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
	"time"
)

// discoverySucceeded сообщает, отдал ли донор настоящее содержимое, а не отказ.
func discoverySucceeded(result Result, err error, contains string) bool {
	if err != nil {
		return false
	}
	if result.Status < 200 || result.Status >= 300 {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(result.Headers.Get("Cf-Mitigated")), "challenge") {
		return false
	}
	body := result.Body
	if result.BodyEncoding == "base64" {
		if decoded, decodeErr := base64.StdEncoding.DecodeString(body); decodeErr == nil {
			body = string(decoded)
		}
	}
	if challengeBody(body) || len(body) == 0 {
		return false
	}
	return contains == "" || strings.Contains(body, contains)
}

// challengeBody опознаёт частые страницы-заглушки Cloudflare и подобных защит.
func challengeBody(body string) bool {
	for _, marker := range []string{"_cf_chl_opt", "Attention Required", "Just a moment"} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(marker)) {
			return true
		}
	}
	return false
}

// discoverFetchMethod прогоняет лестницу эскалации и возвращает первый сработавший способ.
func discoverFetchMethod(ctx context.Context, target, contains string, solver solverConfig, timeout time.Duration, out io.Writer) error {
	defaultTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return errors.New("стандартный HTTP-транспорт недоступен")
	}
	plainTransport := defaultTransport.Clone()
	defer plainTransport.CloseIdleConnections()

	pool := newFingerprintPool()
	defer pool.close()
	fingerprintTransport, err := pool.transport("chrome_154", nil)
	if err != nil {
		return err
	}

	browser := newBrowserFetcher("", false, 1)
	defer browser.Close()

	var pass *cachedPass
	if solver.baseURL != "" {
		pass = newCachedPass(newRetryingSolver(newFlareSolverr(solver.baseURL, solver.timeout), solver.attempts, solver.backoff))
	}

	timeoutMS := int(timeout / time.Millisecond)
	plainFetcher := &PlainFetcher{Transport: plainTransport}
	fingerprintFetcher := &PlainFetcher{Transport: fingerprintTransport}

	if operation, ok := tryDiscovery(ctx, plainFetcher, Operation{Mode: "plain", Request: &Request{URL: target}, TimeoutMS: timeoutMS}, timeout, contains); ok {
		return writeDiscoveryReport(out, "plain", operation)
	}
	if operation, ok := tryDiscovery(ctx, fingerprintFetcher, Operation{Mode: "plain", Request: &Request{URL: target}, TLSFingerprint: "chrome_154", TimeoutMS: timeoutMS}, timeout, contains); ok {
		return writeDiscoveryReport(out, "tls_fingerprint", operation)
	}
	captureCtx, cancel := context.WithTimeout(ctx, timeout)
	headers, captureErr := browser.captureDocumentHeaders(captureCtx, target)
	cancel()
	if captureErr == nil && len(headers) > 0 {
		if operation, ok := tryDiscovery(ctx, plainFetcher, Operation{Mode: "plain", Request: &Request{URL: target, Headers: headers}, TimeoutMS: timeoutMS}, timeout, contains); ok {
			return writeDiscoveryReport(out, "plain+headers", operation)
		}
	}
	if pass != nil {
		cloudflared := &cloudflaredFetcher{solver: pass, next: &PlainFetcher{Transport: fingerprintTransport}}
		if operation, ok := tryDiscovery(ctx, cloudflared, Operation{Mode: "plain", Request: &Request{URL: target, Cloudflare: true}, TLSFingerprint: "chrome_154", TimeoutMS: timeoutMS}, timeout, contains); ok {
			return writeDiscoveryReport(out, "tls_fingerprint+cloudflare", operation)
		}
	}
	if operation, ok := tryDiscovery(ctx, browser, Operation{Mode: "browser", Request: &Request{URL: target}, TimeoutMS: timeoutMS}, timeout, contains); ok {
		return writeDiscoveryReport(out, "browser", operation)
	}
	return errors.New("ни один способ не дал настоящее содержимое")
}

// tryDiscovery проверяет один шаг лестницы и сообщает, дал ли он настоящее содержимое.
func tryDiscovery(ctx context.Context, fetcher Fetcher, operation Operation, timeout time.Duration, contains string) (Operation, bool) {
	if err := operation.validate(); err != nil {
		return operation, false
	}
	attemptCtx, cancel := context.WithTimeout(ctx, timeout)
	result, fetchErr := fetcher.Fetch(attemptCtx, operation)
	cancel()
	return operation, discoverySucceeded(result, fetchErr, contains)
}

func writeDiscoveryReport(out io.Writer, method string, operation Operation) error {
	payload, err := json.MarshalIndent(operation, "", "  ")
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Способ: %s\nОперация:\n%s\n", method, payload); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Команда (hobot serve):\ncurl -sS http://127.0.0.1:3030/fetch -H 'Content-Type: application/json' -d '%s'\n", jsonEscape(string(payload)))
	return err
}

func jsonEscape(raw string) string {
	replacer := strings.NewReplacer("'", `'\''`)
	return replacer.Replace(raw)
}
