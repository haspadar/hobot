package hobot

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

type discoveryRow struct {
	item    discoveryAttempt
	elapsed time.Duration
}

// The active display owns an alternate screen. Completed rows are printed back
// to the normal screen at exit, so resizing cannot leave wrapped progress debris.
// Only the live loop writes while a stage is running; every stop joins that loop.
type discoveryCompact struct {
	terminal      *discoveryTerminal
	proxy, header string
	proxyCode     string
	headers       []string
	rows          []discoveryRow
	details       bool
	keys          <-chan byte
	release       func()
	opened        bool
}

func (c *discoveryCompact) open() {
	c.keys, c.release = discoveryKeys(os.Stdin)
	c.opened = true
	c.terminal.write("\033[?1049h\033[?25l")
}

func (c *discoveryCompact) close() {
	if !c.opened {
		return
	}
	if c.release != nil {
		c.release()
		c.release = nil
	}
	// Restore the screen even after a previous write failed.
	_, _ = fmt.Fprint(c.terminal.out, "\033[?25h\033[?1049l")
	c.opened = false
}

func (c *discoveryCompact) dimensions() (int, int) {
	width, height := c.terminal.width, c.terminal.height
	if height <= 0 {
		height = 24
	}
	if f, ok := c.terminal.out.(*os.File); ok {
		if w, h, err := term.GetSize(int(f.Fd())); err == nil && w > 0 && h > 0 {
			width, height = w, h
		}
	}
	return width, height
}

func (c *discoveryCompact) row(index int, row discoveryRow, width int) string {
	method := row.item.Method
	if width < 60 && method == "tls_fingerprint" {
		method = "tls"
	}
	verdict := compactVerdict(row.item)
	if width < 40 {
		switch method {
		case "browser":
			method = "web"
		case "cloudflare":
			method = "cf"
		case "flaresolverr":
			method = "fs"
		}
		switch row.item.Outcome {
		case "success":
			verdict = fmt.Sprintf("%d OK", row.item.SourceStatus)
		case "content_mismatch":
			verdict = fmt.Sprintf("%d mismatch", row.item.SourceStatus)
		case "refusal":
			verdict = fmt.Sprintf("%d denied", row.item.SourceStatus)
		case "source_status":
			verdict = fmt.Sprintf("%d", row.item.SourceStatus)
		}
		return discoveryProgressRow(fmt.Sprintf("%d/%d %s %s %.1fs", index+1, c.terminal.total, method, verdict, row.elapsed.Seconds()), width)
	}
	digits := max(2, len(strconv.Itoa(max(c.terminal.total, index+1))))
	methodWidth := 15
	if width < 60 {
		methodWidth = 11
	}
	verdictWidth := max(1, min(23, width-1-(2*digits+methodWidth+13)))
	verdict = discoveryProgressRow(verdict, verdictWidth+1)
	return discoveryProgressRow(fmt.Sprintf("%*d/%-*d  %-*s  %-*s %6.1fs", digits, index+1, digits, c.terminal.total, methodWidth, method, verdictWidth, verdict, row.elapsed.Seconds()), width)
}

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

func compactCode(item discoveryAttempt) string {
	if item.Outcome == "success" {
		return green
	}
	switch item.Outcome {
	case "refusal", "content_mismatch", "empty_body", "source_status":
		return amber
	default:
		return red
	}
}

func (c *discoveryCompact) stageLine(text, code string, width int) string {
	mark := "✓"
	switch code {
	case "", muted:
		code, mark = muted, "·"
	case amber, red:
		mark = "!"
	}
	return c.terminal.paint(code, discoveryProgressRow(mark+" "+text, width))
}

func (c *discoveryCompact) draw(active string, elapsed time.Duration) {
	t := c.terminal
	width, height := c.dimensions()
	lines := []string{c.proxy, c.header}
	if lines[0] == "" {
		lines[0] = "Proxies  pending"
	}
	if lines[1] == "" {
		lines[1] = "Headers  pending"
	}
	lines[0] = c.stageLine(lines[0], c.proxyCode, width)
	code := green
	if c.header == "" {
		code = muted
	}
	lines[1] = c.stageLine(lines[1], code, width)
	mode := "show"
	if c.details {
		mode = "hide"
	}
	hint := "Details unavailable · stdin is not interactive"
	if c.keys != nil {
		hint = "d " + mode + " details · Ctrl+C stop"
	}
	lines = append(lines, discoveryProgressRow(hint, width), "")
	limit := max(1, height-1)
	// Even a very short resized screen must retain current activity.
	lines = lines[:min(len(lines), max(0, limit-1))]
	tail := []string{fmt.Sprintf("› %s  %.1fs", active, elapsed.Seconds())}
	if c.details {
		tail = append(tail, c.headers[:min(len(c.headers), limit-len(lines)-1)]...)
	}
	// Keep stages and key hint pinned, then the newest completed rows and activity.
	capacity := max(0, limit-len(lines)-len(tail))
	if c.details {
		capacity /= 2
	}
	first := max(0, len(c.rows)-capacity)
	for i := first; i < len(c.rows); i++ {
		row := c.row(i, c.rows[i], width)
		lines = append(lines, t.paint(compactCode(c.rows[i].item), row))
		if c.details {
			item := c.rows[i].item
			detail := "  " + safeLabel(item.Route) + " · " + safeLabel(discoveryAttemptText(item))
			lines = append(lines, t.paint(muted, discoveryProgressRow(detail, width)))
		}
	}
	for _, line := range tail {
		lines = append(lines, t.paint(cyan, discoveryProgressRow(line, width)))
	}
	t.write("\033[H")
	for i, line := range lines {
		t.write("\033[2K%s", line)
		if i < len(lines)-1 {
			t.write("\r\n")
		}
	}
	t.write("\033[J")
}

func (c *discoveryCompact) live(label func() string) func() {
	start := time.Now()
	c.draw(label(), 0)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case key, ok := <-c.keys:
				if !ok {
					c.keys = nil
					continue
				}
				if key == 'd' || key == 'D' {
					c.details = !c.details
					c.draw(label(), time.Since(start))
				}
			case <-ticker.C:
				c.draw(label(), time.Since(start))
			}
		}
	}()
	return func() { close(stop); <-done }
}

func (c *discoveryCompact) attempt(item discoveryAttempt, trace *diagnosticTrace) func(discoveryAttempt) {
	t := c.terminal
	t.count++
	start := time.Now()
	stop := c.live(func() string {
		label := fmt.Sprintf("%d/%d %s", t.count, t.total, item.Method)
		if c.details {
			trace.mu.Lock()
			phase := trace.phase
			trace.mu.Unlock()
			label += " · " + safeLabel(item.Route) + " · " + strings.ReplaceAll(phase, "_", " ")
		}
		return label
	})
	return func(result discoveryAttempt) {
		stop()
		c.rows = append(c.rows, discoveryRow{result, time.Since(start)})
	}
}

func (c *discoveryCompact) finish(report discoveryReport) error {
	c.close()
	t := c.terminal
	width, _ := c.dimensions()
	if c.proxy != "" {
		t.write("%s\n", c.stageLine(c.proxy, c.proxyCode, width))
	}
	if c.header != "" {
		t.write("%s\n", c.stageLine(c.header, green, width))
	}
	for i, row := range c.rows {
		t.write("%s\n", t.paint(compactCode(row.item), c.row(i, row, width)))
	}
	if report.StopReason != "" {
		t.write("%s\n", t.paint(amber, "Stopped: "+discoveryStopText(report.StopReason)))
	}
	t.write("%d attempts in %.1fs\n", len(c.rows), time.Since(t.started).Seconds())
	store := &discoveryReplayStore{}
	defer store.close()
	warnings := make(map[string]bool)
	heading := false
	for _, item := range report.Attempts {
		if item.Outcome != "success" || item.SourceStatus != 200 || item.Operation == nil || item.Command == "" {
			continue
		}
		id, err := store.save(*item.Operation, item.replaySolver)
		if err != nil {
			if !warnings[err.Error()] {
				t.write("%s\n", t.paint(amber, "Replay unavailable: "+err.Error()))
				warnings[err.Error()] = true
			}
			continue
		}
		if !heading {
			t.write("\n%s\n", t.paint("1;36", "Replay successful HTTP 200 variants"))
			heading = true
		}
		t.write("\n%s\nhobot fetch --replay %s\n", safeLabel(item.Method+" | "+item.Route), id)
	}
	return t.err
}
