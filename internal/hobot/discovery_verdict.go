package hobot

import (
	"fmt"
	"net/http"
)

func compactVerdict(item discoveryAttempt) string {
	status := ""
	if item.SourceStatus != 0 {
		status = fmt.Sprint(item.SourceStatus) + " "
	}
	switch item.Outcome {
	case "timeout":
		return status + "Timeout"
	case "cancelled":
		return status + "Cancelled"
	case "success":
		return status + "Matched"
	case "content_mismatch":
		return status + "Mismatch"
	case "empty_body":
		return status + "Empty body"
	case "refusal":
		if item.SourceStatus == 401 || item.SourceStatus == 403 {
			return status + http.StatusText(item.SourceStatus)
		}
		return status + "Challenge"
	case "source_status":
		if item.SourceStatus == 429 {
			return status + "Rate limit"
		}
		return status + http.StatusText(item.SourceStatus)
	case "proxy_unavailable":
		return status + "Proxy offline"
	case "unsafe_method_blocked":
		return status + "Unsafe method blocked"
	case "child_target_blocked":
		return status + "Child target blocked"
	default:
		return status + "Error"
	}
}
