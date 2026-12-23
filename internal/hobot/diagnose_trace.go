package hobot

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
)

type diagnosticKey struct{}
type diagnosticHop struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
}
type diagnosticTrace struct {
	allowPageMethods bool // Immutable; enabled only for the URL discovery browser attempt.
	childTarget      bool
	mu               sync.Mutex
	phase            string
	phaseChanged     func(string)
	status           int
	headers          http.Header
	finalURL         string
	hops             []diagnosticHop
	refused          bool
	unsafe           bool
}

var errDiagnosticRefusal = errors.New("source refused access")
var errDiagnosticUnsafe = errors.New("unsafe network method blocked")

func diagnosticFrom(ctx context.Context) *diagnosticTrace {
	trace, _ := ctx.Value(diagnosticKey{}).(*diagnosticTrace)
	return trace
}
func diagnosticPhase(ctx context.Context, phase string) {
	if t := diagnosticFrom(ctx); t != nil {
		t.mu.Lock()
		t.phase = phase
		t.mu.Unlock()
		if t.phaseChanged != nil {
			t.phaseChanged(phase)
		}
	}
}
func (t *diagnosticTrace) response(raw string, status int, headers http.Header) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finalURL = raw
	t.status = status
	t.headers = headers.Clone()
	t.hops = append(t.hops, diagnosticHop{URL: diagnosticURL(raw), Status: status})
	if status == 401 || status == 403 || strings.EqualFold(headers.Get("Cf-Mitigated"), "challenge") {
		t.refused = true
	}
}
func (t *diagnosticTrace) challenge(body string) bool {
	if strings.Contains(body, "_cf_chl_opt") {
		t.mu.Lock()
		t.refused = true
		t.mu.Unlock()
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.refused
}

// unsafeMethodBlocked governs request admission; refusal is classification only.
func (t *diagnosticTrace) unsafeMethodBlocked() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.unsafe
}

type diagnosticTransport struct {
	next  http.RoundTripper
	trace *diagnosticTrace
}

func (t diagnosticTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !safeDiagnosticMethod(req.Method) {
		return nil, errDiagnosticUnsafe
	}
	if t.trace.unsafeMethodBlocked() {
		return nil, errDiagnosticUnsafe
	}
	diagnosticPhase(req.Context(), "network")
	response, err := t.next.RoundTrip(req)
	if response != nil {
		t.trace.response(req.URL.String(), response.StatusCode, response.Header)
		diagnosticPhase(req.Context(), "body")
		response.Body = &diagnosticBody{ReadCloser: response.Body, trace: t.trace}
	}
	return response, err
}

// Inspect streamed bytes too, including a marker split across reads, before extraction.
type diagnosticBody struct {
	io.ReadCloser
	trace *diagnosticTrace
	tail  string
}

func (b *diagnosticBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		combined := b.tail + string(p[:n])
		b.trace.challenge(combined)
		if len(combined) > 32 {
			combined = combined[len(combined)-32:]
		}
		b.tail = combined
	}
	return n, err
}
