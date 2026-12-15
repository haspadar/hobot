package hobot

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
)

// Response facts are shared; replay, circuit accounting and pass eviction retain
// their own policies. In particular legacy body timeouts differ from policy retry.
type responseFacts struct {
	status      int
	challenge   bool
	retryAfter  bool
	timeout     bool
	interrupted bool
	refused     bool
	transport   bool
	canceled    bool
}

func headerPresent(headers http.Header, name string) bool {
	for key := range headers {
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}

func responseFactsFor(result Result, err error) responseFacts {
	var network net.Error
	var dns *net.DNSError
	return responseFacts{
		status:      result.Status,
		challenge:   headerPresent(result.Headers, "Cf-Mitigated"),
		retryAfter:  headerPresent(result.Headers, "Retry-After"),
		timeout:     errors.As(err, &network) && network.Timeout(),
		interrupted: errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET),
		refused:     errors.Is(err, syscall.ECONNREFUSED),
		transport:   errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNREFUSED) || (errors.As(err, &dns) && dns.IsTemporary),
		canceled:    errors.Is(err, context.Canceled),
	}
}

func (f responseFacts) gatewayFailure() bool {
	return f.status == 502 || f.status == 503 || f.status == 504
}

func (f responseFacts) legacyTemporary(err error) bool {
	if err != nil {
		// Preserve the established legacy exception for timeouts after HTTP 403.
		if f.interrupted && f.status >= 400 && !f.gatewayFailure() {
			return false
		}
		return f.interrupted || f.refused || f.timeout
	}
	return !f.challenge && f.gatewayFailure()
}

func (f responseFacts) invalidatesPass() bool { return f.status == http.StatusForbidden || f.challenge }
