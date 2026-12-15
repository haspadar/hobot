package hobot

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

const (
	cyan  = "36"
	green = "32"
	amber = "33"
	red   = "31"
	muted = "2"
)

type discoveryTerminal struct {
	compact    *discoveryCompact
	total      int
	verbosity  int
	plain      bool
	stepNumber int
	stage      string
	out        io.Writer
	color      bool
	width      int
	height     int
	started    time.Time
	count      int
	err        error
}

func newDiscoveryTerminal(out io.Writer, raw string, json bool, level int) *discoveryTerminal {
	f, ok := out.(*os.File)
	if json {
		return nil
	}
	if !ok || os.Getenv("TERM") == "dumb" || !term.IsTerminal(int(f.Fd())) {
		if level != 1 {
			return nil
		}
		return &discoveryTerminal{out: out, verbosity: level, plain: true}
	}
	width, height, _ := term.GetSize(int(f.Fd()))
	if width <= 0 {
		width = 80
	}
	t := &discoveryTerminal{verbosity: level, out: out, color: os.Getenv("NO_COLOR") == "", width: width, height: height, started: time.Now()}
	if level == 0 {
		t.compact = &discoveryCompact{terminal: t}
		t.compact.open()
	}
	u, _ := url.Parse(raw)
	if level >= 2 {
		t.write("\n  %s  %s  %s\n\n", t.paint("1;36", "hobot"), t.paint(muted, "/ discover"), safeLabel(u.Host))
	}
	return t
}

func safeLabel(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return '?'
		}
		return r
	}, s)
}

func (t *discoveryTerminal) paint(code, s string) string {
	if !t.color {
		return s
	}
	return "\033[" + code + "m" + s + "\033[0m"
}

func (t *discoveryTerminal) write(format string, args ...any) {
	if t.err == nil {
		_, t.err = fmt.Fprintf(t.out, format, args...)
	}
}

// Only the ticker writes while the attempt runs. Join it before committing a row.
func (t *discoveryTerminal) live(label func() string) func() {
	if t.compact != nil {
		return t.compact.live(label)
	}
	if t.plain {
		return func() {}
	}
	start := time.Now()
	draw := func() {
		elapsed := time.Since(start)
		frames := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
		frame := frames[int(elapsed/(100*time.Millisecond))%len(frames)]
		row := fmt.Sprintf("  %c %5.1fs  %s", frame, elapsed.Seconds(), label())
		width := t.width
		if f, ok := t.out.(*os.File); ok {
			if current, _, err := term.GetSize(int(f.Fd())); err == nil && current > 0 {
				width = current
			}
		}
		if t.verbosity == 0 && width < 40 {
			row = fmt.Sprintf("%.0fs %s", elapsed.Seconds(), label())
		}
		row = discoveryProgressRow(row, width)
		t.write("\r\033[2K%s", t.paint(cyan, row))
	}
	draw()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				draw()
			}
		}
	}()
	return func() { close(stop); <-done; t.write("\r\033[2K") }
}

// All progress labels are ASCII except the single-cell spinner and ellipsis.
// Leave the final cell unused to avoid terminal autowrap.
func discoveryProgressRow(row string, width int) string {
	limit := max(0, width-1)
	runes := []rune(row)
	if len(runes) <= limit {
		return row
	}
	if limit == 0 {
		return ""
	}
	return string(runes[:limit-1]) + "…"
}

func (t *discoveryTerminal) step(n int, title string) {
	t.stepNumber = n
	if t.compact != nil {
		return
	}
	if t.verbosity < 2 {
		return
	}
	t.write("  %s  %s\n", t.paint("1;36", fmt.Sprintf("%d/3", n)), t.paint("1", title))
}

func (t *discoveryTerminal) probes(total int) func([]string, []string) {
	start := time.Now()
	stop := t.live(func() string { return fmt.Sprintf("Checking %d proxies", total) })
	return func(routes, down []string) {
		stop()
		if t.compact != nil {
			text := fmt.Sprintf("Proxies  %d/%d reachable", total-len(down), total)
			if total == 0 {
				text = "Proxies  0 · direct only"
			}
			if routes == nil && down == nil && total > 0 {
				text = fmt.Sprintf("Proxies  %d · interrupted", total)
			}
			t.compact.proxy = text
			t.compact.proxyCode = green
			if len(down) > 0 {
				t.compact.proxyCode = amber
			}
			if total > 0 && total == len(down) {
				t.compact.proxyCode = red
			}
			if total > 0 && routes == nil && down == nil {
				t.compact.proxyCode = amber
			}
			return
		}
		if t.verbosity == 0 {
			return
		}
		if routes == nil && down == nil && total > 0 {
			t.write("    %s\n", t.paint(amber, "Check interrupted"))
			return
		}
		if t.verbosity < 2 {
			t.write("%d/%d proxies reachable\n", total-len(down), total)
			return
		}
		selected := len(routes)
		if selected > 0 && routes[selected-1] == "" {
			selected--
		}
		alive := total - len(down)
		code := green
		if alive == 0 {
			code = red
		} else if len(down) > 0 {
			code = amber
		}
		t.write("    %s  %s  %s\n", t.paint(code, fmt.Sprintf("%d/%d proxies reachable", alive, total)), fmt.Sprintf("%d offline  ·  %d selected", len(down), selected), t.paint(muted, time.Since(start).Round(time.Millisecond).String()))
		if selected > 0 {
			t.write("    %s  %s\n", t.paint(green, "Selected"), safeLabel(strings.Join(routes[:selected], ", ")))
		}
		if len(down) > 0 {
			t.write("    %s   %s\n", t.paint(red, "Offline"), safeLabel(strings.Join(down, ", ")))
		}
		if alive == 0 {
			message := "No usable proxies. Direct access disabled"
			if len(routes) == 1 && routes[0] == "" {
				message = "No usable proxies. Try every direct method"
			}
			t.write("    %s\n", t.paint(amber, message))
		}
		t.write("\n")
	}
}

func (t *discoveryTerminal) attempt(item discoveryAttempt, trace *diagnosticTrace) func(discoveryAttempt) {
	if t.compact != nil {
		return t.compact.attempt(item, trace)
	}
	if t.count == 0 {
		t.step(3, "Try every method")
	}
	if t.verbosity >= 2 && item.Method == "tls_fingerprint" && t.stage != item.Method {
		t.write("\n  %s  chrome_154\n", t.paint(cyan, "TLS profile"))
	}
	t.stage = item.Method
	t.count++
	if t.plain {
		t.write("Trying %s | %s\n", item.Method, safeLabel(item.Route))
	}
	start := time.Now()
	name := fmt.Sprintf("%02d  %-15s  %-18s", t.count, item.Method, safeLabel(item.Route))
	if t.width < 90 {
		name = fmt.Sprintf("%02d  %s  %s", t.count, item.Method, safeLabel(item.Route))
	}
	stop := t.live(func() string {
		trace.mu.Lock()
		phase := trace.phase
		trace.mu.Unlock()
		if phase == "network" {
			phase = "waiting for response"
		}
		if phase == "body" {
			phase = "reading response"
		}
		if t.verbosity == 0 {
			return fmt.Sprintf("#%02d %s", t.count, item.Method)
		}
		return fmt.Sprintf("%02d  %s  %s  %s", t.count, item.Method, safeLabel(item.Route), strings.ReplaceAll(phase, "_", " "))
	})
	return func(result discoveryAttempt) {
		stop()
		if t.verbosity == 0 {
			return
		}
		code, mark, description := red, "×", discoveryAttemptText(result)
		switch result.Outcome {
		case "success":
			code, mark, description = green, "✓", "Matched"
		case "refusal":
			code, mark, description = amber, "!", "Refused / challenge"
		case "source_status", "content_mismatch", "empty_body":
			code, mark = amber, "!"
		}
		status := "   "
		if result.SourceStatus != 0 {
			status = fmt.Sprint(result.SourceStatus)
		}
		t.write("  %s  %s  %s  %s  %s\n", t.paint(code, mark), name, t.paint(muted, fmt.Sprintf("%5.1fs", time.Since(start).Seconds())), t.paint(code, status), description)
	}
}

func (t *discoveryTerminal) finish(report discoveryReport) error {
	if t.compact != nil {
		return t.compact.finish(report)
	}
	if t.verbosity < 2 {
		if t.err != nil {
			return t.err
		}
		return writeDiscoverySummary(t.out, report)
	}
	for t.stepNumber < 3 {
		next := t.stepNumber + 1
		t.step(next, []string{"", "Check proxies", "Capture browser headers", "Try every method"}[next])
		t.write("    %s\n", t.paint(muted, "Skipped"))
	}
	code, title, detail := red, "Stopped", discoveryStopText(report.StopReason)
	if report.StopReason == "" {
		successes := 0
		for _, item := range report.Attempts {
			if item.Outcome == "success" {
				successes++
			}
		}
		code, title, detail = green, "Completed", fmt.Sprintf("%d successful methods", successes)
	}
	noun := "attempts"
	if t.count == 1 {
		noun = "attempt"
	}
	t.write("\n  %s  %s  %s\n", t.paint("1;"+code, title), detail, t.paint(muted, fmt.Sprintf("· %d %s in %.1fs", t.count, noun, time.Since(t.started).Seconds())))
	for _, item := range report.Attempts {
		if item.Command != "" {
			t.write("\n  %s | %s\n%s\n", item.Method, safeLabel(item.Route), item.Command)
		}
	}
	t.write("\n")
	return t.err
}

func (t *discoveryTerminal) headers(headers map[string]string, virtual bool) {
	if t.compact != nil {
		t.compact.header = "Headers  captured from Chromium"
		for _, name := range []string{"User-Agent", "Accept", "Accept-Language"} {
			if value := headers[name]; value != "" {
				t.compact.headers = append(t.compact.headers, name+": "+safeLabel(value))
			}
		}
		return
	}
	if t.verbosity == 0 {
		return
	}
	if t.verbosity < 2 {
		t.write("Browser headers captured\n")
		return
	}
	source := "✓ Chromium"
	if virtual {
		source += " · Xvfb"
	}
	t.write("    %s  %s\n", t.paint(green, source), t.paint(muted, "Captured before sending"))
	for _, key := range []string{"User-Agent", "Accept", "Accept-Language"} {
		if value := headers[key]; value != "" {
			value = safeLabel(value)
			width := max(16, t.width-22)
			if key == "Accept" && len(value) > width {
				value = value[:width-3] + "..."
			}
			for offset := 0; offset < len(value); {
				end := min(len(value), offset+width)
				if end < len(value) {
					if cut := strings.LastIndexByte(value[offset:end], ' '); cut > 0 {
						end = offset + cut + 1
					}
				}
				label := ""
				if offset == 0 {
					label = key
				}
				t.write("    %s  %s\n", t.paint(muted, fmt.Sprintf("%-15s", label)), value[offset:end])
				offset = end
			}
		}
	}
	t.write("\n")
}
