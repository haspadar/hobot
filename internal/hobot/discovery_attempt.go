package hobot

import (
	"context"
	"errors"
)

// discoveryAttempt contains only bounded classifications, never upstream data.
type discoveryAttempt struct {
	replaySolver       diagnosticSolver
	Operation          *Operation `json:"operation,omitempty"`
	Command            string     `json:"command,omitempty"`
	ContentCheckFailed string     `json:"content_check_failed,omitempty"`
	Method             string     `json:"method"`
	Route              string     `json:"route"`
	SourceStatus       int        `json:"source_status,omitempty"`
	Outcome            string     `json:"outcome"`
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
	switch outcome {
	case "proxy_unavailable":
		return "proxy connection unavailable"
	case "success":
		return "success: matching content"
	case "empty_body":
		return "empty response"
	case "content_mismatch":
		return "content did not match"
	case "source_status":
		return "source status outside 2xx"
	case "refusal":
		return "source refusal or challenge"
	case "timeout":
		return "timeout"
	case "cancelled":
		return "cancelled"
	case "headers_unavailable":
		return "no usable Chromium User-Agent (check Chrome and the display)"
	case "unsafe_method_blocked":
		return "unsafe network method blocked"
	case "child_target_blocked":
		return "browser child target blocked"
	default:
		return "execution error"
	}
}

func discoveryStopText(reason string) string {
	switch reason {
	case "budget":
		return "total time budget exhausted"
	case "no_match":
		return "attempted methods returned no matching content"
	default:
		return discoveryOutcomeText(reason)
	}
}

func discoveryAttemptText(item discoveryAttempt) string {
	if item.Outcome == "content_mismatch" && item.ContentCheckFailed != "" {
		return "Failed " + item.ContentCheckFailed
	}
	return discoveryOutcomeText(item.Outcome)
}
