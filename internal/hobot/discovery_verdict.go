package hobot

import (
	"fmt"
	"net/http"
)

type discoveryCategory uint8

const (
	discoveryFailure discoveryCategory = iota
	discoveryWarning
	discoverySuccess
)

// One description owns stable codes and semantic presentation. Renderers choose
// their own colors and layout; HTTP status and condition labels refine the text.
type discoveryDescription struct {
	code, label, detail string
	category            discoveryCategory
}

func describeDiscoveryOutcome(code string) discoveryDescription {
	d := discoveryDescription{code: code, label: "Error", detail: "execution error"}
	switch code {
	case "success":
		d.label, d.detail, d.category = "Matched", "success: matching content", discoverySuccess
	case "empty_body":
		d.label, d.detail, d.category = "Empty body", "empty response", discoveryWarning
	case "content_mismatch":
		d.label, d.detail, d.category = "Mismatch", "content did not match", discoveryWarning
	case "source_status":
		d.label, d.detail, d.category = "Source status", "source status outside 2xx", discoveryWarning
	case "refusal":
		d.label, d.detail, d.category = "Challenge", "source refusal or challenge", discoveryWarning
	case "proxy_unavailable":
		d.label, d.detail = "Proxy offline", "proxy connection unavailable"
	case "timeout":
		d.label, d.detail = "Timeout", "timeout"
	case "skipped":
		d.label, d.detail, d.category = "Skipped", "skipped", discoveryWarning
	case "cancelled":
		d.label, d.detail = "Cancelled", "cancelled"
	case "headers_unavailable":
		d.label, d.detail = "Headers unavailable", "no usable Chromium User-Agent (check Chrome and the display)"
	case "unsafe_method_blocked":
		d.label, d.detail = "Unsafe method blocked", "unsafe network method blocked"
	case "child_target_blocked":
		d.label, d.detail = "Child target blocked", "browser child target blocked"
	}
	return d
}

func describeDiscoveryAttempt(item discoveryAttempt) discoveryDescription {
	d := describeDiscoveryOutcome(item.Outcome)
	switch {
	case d.code == "content_mismatch" && item.ContentCheckFailed != "":
		d.detail = "Failed " + item.ContentCheckFailed
	case d.code == "refusal" && (item.SourceStatus == 401 || item.SourceStatus == 403):
		d.label = http.StatusText(item.SourceStatus)
	case d.code == "source_status" && item.SourceStatus == 429:
		d.label = "Rate limit"
	case d.code == "source_status":
		d.label = http.StatusText(item.SourceStatus)
	}
	return d
}

func compactVerdict(item discoveryAttempt) string {
	label := describeDiscoveryAttempt(item).label
	if item.SourceStatus != 0 {
		return fmt.Sprint(item.SourceStatus) + " " + label
	}
	return label
}
