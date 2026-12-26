package hobot

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
	"syscall"

	"github.com/chromedp/chromedp"
)

// Keep trusted operation metadata separate from untrusted error text.
type operationError struct {
	label string
	cause error
}

func (e *operationError) Error() string { return e.label + ": " + e.cause.Error() }
func (e *operationError) Unwrap() error { return e.cause }

var resultIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,63}$`)

func resultError(name string, cause error) error {
	label := fmt.Sprintf("result %q", name)
	if !resultIdentifier.MatchString(name) {
		// Preserve the internal detail for offline extraction, without marking
		// arbitrary strings as safe context for a public fetch error.
		return fmt.Errorf("%s: %w", label, cause)
	}
	return &operationError{label, cause}
}

// publicFetchError changes presentation only: Is/As retain the original cause.
type publicFetchError struct {
	reason string
	cause  error
}

func (e *publicFetchError) Error() string { return e.reason }
func (e *publicFetchError) Unwrap() error { return e.cause }

var boundedFailureReason = regexp.MustCompile(`^(response exceeds [0-9]+ bytes|named result values exceed [0-9]+ bytes|embedded JSON sources exceed [0-9]+ bytes|captured responses exceed [0-9]+ bytes|HTML source exceeds [0-9]+ bytes|HTML exceeds [0-9]+ (tokens|nodes or depth [0-9]+)|HTML extraction exceeds [0-9]+ work units|HTML value exceeds [0-9]+ bytes|solver answered HTTP [1-5][0-9][0-9])$`)

func safeFetchError(err error) error {
	if err == nil {
		return nil
	}
	var op *operationError
	if errors.As(err, &op) {
		return &publicFetchError{op.label + ": " + safeFetchError(op.cause).Error(), err}
	}
	var safe *publicFetchError
	if errors.As(err, &safe) {
		return &publicFetchError{safe.reason, err}
	}
	var reason string
	switch {
	case errors.Is(err, errUpstreamIdleTimeout):
		reason = "upstream idle timeout"
	case errors.Is(err, context.Canceled):
		reason = "operation canceled"
	case errors.Is(err, context.DeadlineExceeded):
		reason = "operation deadline exceeded"
	case errors.Is(err, errBrowserByteEventsFull):
		reason = errBrowserByteEventsFull.Error()
	case errors.Is(err, errNoFreeProxy):
		reason = errNoFreeProxy.Error()
	case errors.Is(err, errNoDiscoveredProxy):
		reason = errNoDiscoveredProxy.Error()
	case errors.Is(err, errDiscoveryCacheBusy):
		reason = errDiscoveryCacheBusy.Error()
	case errors.Is(err, errBrowserBusy):
		reason = errBrowserBusy.Error()
	case errors.Is(err, errHostBusy):
		reason = errHostBusy.Error()
	case errors.Is(err, errCircuitOpen):
		reason = errCircuitOpen.Error()
	case errors.Is(err, errSolverBusy):
		reason = errSolverBusy.Error()
	case errors.Is(err, io.ErrUnexpectedEOF):
		reason = "unexpected EOF"
	case errors.Is(err, io.EOF):
		reason = "EOF"
	case errors.Is(err, syscall.ECONNRESET):
		reason = "connection reset"
	case errors.Is(err, syscall.ECONNREFUSED):
		reason = "connection refused"
	case errors.Is(err, gzip.ErrHeader):
		reason = "invalid gzip header"
	case errors.Is(err, gzip.ErrChecksum):
		reason = "invalid gzip checksum"
	default:
		reason = stableFailureReason(err)
	}
	return &publicFetchError{reason, err}
}

func stableFailureReason(err error) string {
	var dns *net.DNSError
	if errors.As(err, &dns) {
		if dns.IsTimeout {
			return "upstream DNS timeout"
		}
		return "upstream DNS lookup failed"
	}
	var certificate *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	if errors.As(err, &certificate) || errors.As(err, &authority) || errors.As(err, &hostname) || errors.As(err, &invalid) {
		return "upstream TLS certificate verification failed"
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return "upstream network timeout"
	}
	var load *chromedp.LoadError
	if errors.As(err, &load) {
		switch load.ErrorText {
		case "net::ERR_CONNECTION_RESET", "net::ERR_CONNECTION_CLOSED", "net::ERR_CONNECTION_REFUSED", "net::ERR_EMPTY_RESPONSE",
			"net::ERR_TIMED_OUT", "net::ERR_CONNECTION_TIMED_OUT", "net::ERR_NAME_NOT_RESOLVED", "net::ERR_CERT_AUTHORITY_INVALID",
			"net::ERR_CERT_DATE_INVALID", "net::ERR_CERT_COMMON_NAME_INVALID", "net::ERR_SSL_PROTOCOL_ERROR", "net::ERR_ABORTED":
			return "browser navigation failed: " + load.ErrorText
		}
		return "browser navigation failed"
	}
	// Only complete known reasons are exposed. Never publish arbitrary transport,
	// Chromium or solver text, URLs or source values.
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		message := cause.Error()
		if boundedFailureReason.MatchString(message) {
			return message
		}
		for _, suffix := range []string{"required element missing", "expected signed base-ten int64"} {
			if strings.HasSuffix(message, ": "+suffix) {
				return suffix
			}
		}
		switch message {
		case "too many redirects", "invalid redirect URL", "result element was not found", "unsupported content encoding for structured extraction",
			"source is not valid JSON", "JSON pointer does not resolve to a value", "JSON value exceeds the result size limit",
			"required element missing", "solver response exceeds size limit", "solver returned invalid JSON",
			"solver response requires one JSON document", "solver failed to obtain clearance", "solver returned an incomplete pass",
			"solver returned an invalid pass", "solver timeout must be at least 1ms":
			return message
		}
	}
	return "upstream request failed"
}

func publicValidationMessage(err error) string {
	var syntax *json.SyntaxError
	var value *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &value) {
		return "invalid JSON document or field type"
	}
	var safe *publicFetchError
	if errors.As(err, &safe) {
		return safe.reason
	}
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	if strings.HasPrefix(err.Error(), "duplicate field ") {
		return "duplicate JSON field"
	}
	if strings.HasPrefix(err.Error(), "retry_policy ") && strings.HasSuffix(err.Error(), " must not be null") {
		return "retry_policy fields must not be null"
	}
	// Validation has no I/O, but quoted field names and selector values can carry
	// caller data. Keep the stable surrounding explanation.
	return quotedErrorValue.ReplaceAllString(err.Error(), `"<value>"`)
}

var quotedErrorValue = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
