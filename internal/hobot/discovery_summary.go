package hobot

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

func writeDiscoverySummary(out io.Writer, report discoveryReport) error {
	noun := "proxies"
	if report.proxyCount == 1 {
		noun = "proxy"
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%d %s\n", report.proxyCount, noun)
	for _, item := range report.Attempts {
		if len(item.Hops) > 1 {
			fmt.Fprintf(&text, "URL: %s\n", item.InitialURL)
			for _, hop := range item.Hops {
				fmt.Fprintf(&text, "  %d %s\n", hop.Status, hop.URL)
			}
			if item.FinalURL != "" {
				fmt.Fprintf(&text, "Final URL: %s\n", item.FinalURL)
			}
		}
	}
	var methods []string
	seen := make(map[string]bool)
	for _, item := range report.Attempts {
		if !item.Superseded && describeDiscoveryAttempt(item).category == discoverySuccess && !seen[item.Method] {
			methods = append(methods, item.Method)
			seen[item.Method] = true
		}
	}
	if len(methods) > 0 {
		fmt.Fprintf(&text, "Matched content via %s\n", strings.Join(methods, ", "))
	}
	if report.StopReason != "" {
		fmt.Fprintf(&text, "Stopped: %s\n", discoveryStopDescription(report))
	}
	_, err := io.WriteString(out, text.String())
	return err
}

// no_match is the stable JSON code for an exhausted unsuccessful series. Text
// describes the actual attempts instead of assuming they returned content.
func discoveryStopDescription(report discoveryReport) string {
	if report.StopReason != "no_match" {
		return discoveryStopText(report.StopReason)
	}
	counts := make(map[string]int)
	var order []string
	for _, item := range report.Attempts {
		if counts[item.Outcome] == 0 {
			order = append(order, item.Outcome)
		}
		counts[item.Outcome]++
	}
	var parts []string
	for _, outcome := range order {
		noun := "attempts"
		if counts[outcome] == 1 {
			noun = "attempt"
		}
		detail := discoveryOutcomeText(outcome)
		switch outcome {
		case "timeout":
			detail = "timed out"
		case "refusal":
			detail = "refused"
		case "content_mismatch":
			detail = "did not match content"
		case "empty_body":
			detail = "returned empty content"
		case "error":
			detail = "failed"
		case "source_status":
			detail = "returned a status outside 2xx"
		}
		parts = append(parts, fmt.Sprintf("%d %s %s", counts[outcome], noun, detail))
	}
	if len(parts) == 0 {
		return "no eligible attempts completed"
	}
	return strings.Join(parts, "; ")
}

func discoveryCompletionError(report discoveryReport) error {
	if report.StopReason == "" {
		return nil
	}
	successes := 0
	for _, item := range report.Attempts {
		if !item.Superseded && describeDiscoveryAttempt(item).category == discoverySuccess {
			successes++
		}
	}
	if successes > 0 {
		noun := "attempts"
		if successes == 1 {
			noun = "attempt"
		}
		return fmt.Errorf("automatic discovery stopped with %d successful %s: %s; see report", successes, noun, discoveryStopDescription(report))
	}
	return errors.New("automatic discovery stopped: " + discoveryStopDescription(report) + "; see report")
}
