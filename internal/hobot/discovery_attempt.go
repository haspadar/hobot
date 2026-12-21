package hobot

import (
	"context"
	"errors"
)

var errDiscoverySkipped = errors.New("discovery candidate skipped")

// discoveryAttempt contains only bounded classifications, never upstream data.
type discoveryAttempt struct {
	Superseded         bool            `json:"superseded,omitempty"`
	InitialURL         string          `json:"initial_url,omitempty"`
	FinalURL           string          `json:"final_url,omitempty"`
	Hops               []diagnosticHop `json:"hops,omitempty"`
	Operation          *Operation      `json:"operation,omitempty"`
	Command            string          `json:"command,omitempty"`
	ContentCheckFailed string          `json:"content_check_failed,omitempty"`
	Method             string          `json:"method"`
	Route              string          `json:"route"`
	SourceStatus       int             `json:"source_status,omitempty"`
	Outcome            string          `json:"outcome"`
}

func discoveryOutcome(result Result, err error, ctx context.Context) string {
	switch {
	case discoveryRefused(result):
		return "refusal"
	case errors.Is(ctx.Err(), context.Canceled):
		return "cancelled"
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errUpstreamIdleTimeout):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case err != nil:
		return "error"
	case result.Status < 200 || result.Status >= 300:
		return "source_status"
	case discoveryBody(result) == "":
		return "empty_body"
	default:
		return "success"
	}
}

func discoveryOutcomeText(outcome string) string {
	return describeDiscoveryOutcome(outcome).detail
}

func discoveryStopText(reason string) string {
	switch reason {
	case "budget":
		return "total time budget exhausted"
	default:
		return discoveryOutcomeText(reason)
	}
}

func discoveryAttemptText(item discoveryAttempt) string {
	return describeDiscoveryAttempt(item).detail
}
