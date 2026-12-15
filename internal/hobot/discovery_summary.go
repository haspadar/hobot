package hobot

import (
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
	var methods []string
	seen := make(map[string]bool)
	for _, item := range report.Attempts {
		if item.Outcome == "success" && !seen[item.Method] {
			methods = append(methods, item.Method)
			seen[item.Method] = true
		}
	}
	if len(methods) > 0 {
		fmt.Fprintf(&text, "Matched content via %s\n", strings.Join(methods, ", "))
	}
	if report.StopReason != "" {
		fmt.Fprintf(&text, "Stopped: %s\n", discoveryStopText(report.StopReason))
	}
	_, err := io.WriteString(out, text.String())
	return err
}
