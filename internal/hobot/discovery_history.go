package hobot

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/haspadar/hobot/internal/discoveryui"
	"golang.org/x/term"
)

// Record bounded event descriptions, never raw errors, credentials or response bodies.
func (t *discoveryTree) debug(command, result string) {
	t.history = append(t.history, fmt.Sprintf("%.1fs  %s  %s", time.Since(t.started).Seconds(), command, result))
}

// The configured order breaks ties between solvers and between equivalent routes.
func preferredDiscoveryAttempt(items []discoveryAttempt) int {
	best, cost := -1, 24
	for i, a := range items {
		if a.Superseded || a.Outcome != "success" || a.Operation == nil || !safeDiscoveryCopyOperation(*a.Operation) {
			continue
		}
		var rank int
		switch a.Method {
		case "plain":
			rank = 0
		case "tls_fingerprint":
			rank = 1
		case "cloudflare":
			rank = 2
		case "cloudflare_tls":
			rank = 3
		case "browser":
			rank = 4
		case "browser_headed":
			rank = 5
		default:
			continue
		}
		if a.Operation.Proxy == "" {
			rank += 6
		}
		// A redacted URL can describe a template, never a runnable operation.
		if a.Command == "" {
			rank += 12
		}
		if rank < cost {
			best, cost = i, rank
		}
	}
	return best
}

type discoveryHistory struct {
	Format  string          `json:"format"`
	Started time.Time       `json:"started"`
	Events  []string        `json:"events"`
	Report  discoveryReport `json:"report"`
}

func (h discoveryHistory) save() (string, error) {
	if shared := os.Getenv("HOBOT_REPORT_DIR"); shared != "" {
		if !filepath.IsAbs(shared) {
			return "", os.ErrInvalid
		}
		return h.saveIn(shared, "report.json")
	}
	temp := filepath.Clean(os.TempDir())
	dir := temp
	// macOS sets TMPDIR to a long, generated path even in a default shell.
	if matched, _ := filepath.Match("/var/folders/*/*/T", dir); matched {
		dir = "/tmp"
	}
	return h.saveWithFallback(dir, temp)
}

func (h discoveryHistory) saveWithFallback(dir, temp string) (string, error) {
	path, err := h.saveIn(dir, "hobot.json")
	if err == nil {
		return path, nil
	}
	// A different user can reserve the predictable name in a shared /tmp.
	if dir != temp {
		return h.saveIn(temp, "hobot.json")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	fallback := filepath.Join(cache, "hobot")
	if err = os.MkdirAll(fallback, 0700); err != nil {
		return "", err
	}
	return h.saveIn(fallback, "hobot.json")
}

// Do not replace unrelated files that happen to use the same short name.
func discoveryReportAvailable(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return os.IsNotExist(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	const prefix = "{\n  \"format\": \"hobot-discovery\""
	var buf [len(prefix)]byte
	_, err = io.ReadFull(f, buf[:])
	return err == nil && string(buf[:]) == prefix
}

func (h discoveryHistory) saveIn(dir, name string) (string, error) {
	path := filepath.Join(dir, name)
	if !discoveryReportAvailable(path) {
		return "", os.ErrExist
	}
	h.Format = "hobot-discovery"
	f, err := os.CreateTemp(dir, ".discover-*.json")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(h)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

// Match encoded strings as a whole so escapes and punctuation inside values
// cannot be mistaken for keys or scalar tokens. Input comes from MarshalIndent.
var discoveryJSONToken = regexp.MustCompile(`"(?:[^"\\]|\\.)*":?|true|false|null|-?[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?`)

func (t *discoveryTerminal) operationJSON(payload string) string {
	if !t.color {
		return payload
	}
	return discoveryJSONToken.ReplaceAllStringFunc(payload, func(token string) string {
		switch {
		case strings.HasSuffix(token, ":"):
			return t.paint(cyan, strings.TrimSuffix(token, ":")) + ":"
		case token[0] == '"':
			return t.paint(green, token)
		case token == "true" || token == "false" || token == "null":
			return t.paint("35", token)
		default:
			return t.paint(amber, token)
		}
	})
}

// Restore only the public row labels, without expanded details or controls.
func (t *discoveryTree) printRows(out io.Writer, text *strings.Builder, terminal *discoveryTerminal) {
	width := 100
	if file, ok := out.(*os.File); ok {
		if columns, _, err := term.GetSize(int(file.Fd())); err == nil && columns > 0 {
			width = columns
		}
	}
	for _, block := range []discoveryui.Block{t.model.Proxies, t.model.Headers} {
		if block.Label != "" {
			fmt.Fprintln(text, terminal.paint(discoveryTone(block.Tone), block.Label))
		}
	}
	if len(t.model.Attempts) == 0 {
		return
	}
	fmt.Fprintf(text, "Attempts  %d/%d\n", len(t.model.Attempts), t.model.Total)
	for _, block := range t.model.Attempts {
		label := discoveryui.AttemptLabel(block, t.model.Total, width)
		fmt.Fprintln(text, terminal.paint(discoveryTone(block.Tone), "  "+strings.TrimRight(label, " ")))
	}
	fmt.Fprintln(text)
}

func discoveryTone(tone discoveryui.Tone) string {
	switch tone {
	case discoveryui.Good:
		return green
	case discoveryui.Warning:
		return amber
	case discoveryui.Bad:
		return red
	default:
		return muted
	}
}

// Only method selectors travel to another client. The private report keeps
// the diagnostic route, captured headers and timing settings.
type discoveryClientRequest struct {
	Mode           string  `json:"mode,omitempty"`
	BrowserMode    string  `json:"browser_mode,omitempty"`
	TLSFingerprint string  `json:"tls_fingerprint,omitempty"`
	Request        Request `json:"request"`
}

func clientRequestForDiscovery(o Operation) discoveryClientRequest {
	client := discoveryClientRequest{
		TLSFingerprint: o.TLSFingerprint,
		Request:        Request{URL: o.Request.URL, Solver: o.Request.Solver},
	}
	if o.Mode == "browser" {
		client.Mode = o.Mode
		client.BrowserMode = o.BrowserMode
	}
	return client
}

func (t *discoveryTree) printResults(out io.Writer, report discoveryReport) error {
	var text strings.Builder
	terminal := discoveryTerminal{color: os.Getenv("NO_COLOR") == ""}
	t.printRows(out, &text, &terminal)
	report.Attempts = append([]discoveryAttempt(nil), report.Attempts...)
	best := preferredDiscoveryAttempt(report.Attempts)
	report.Method, report.Operation, report.OperationTemplate = "", nil, nil
	if best >= 0 {
		item := report.Attempts[best]
		selected := *item.Operation
		report.Method = item.Method
		report.URLRedacted = item.Command == ""
		if report.URLRedacted {
			request := *selected.Request
			request.URL = "REPLACE_WITH_TESTED_URL"
			selected.Request = &request
			report.OperationTemplate = &selected
		} else {
			report.Operation = &selected
		}
		payload, err := json.MarshalIndent(clientRequestForDiscovery(selected), "", "  ")
		if err != nil {
			return err
		}
		label := fmt.Sprintf("%s · %s", discoveryMethod(item.Method), t.routes.label(item))
		fmt.Fprintln(&text, terminal.paint(green, label), "·", t.model.Summary)
		if item.Command == "" {
			fmt.Fprintln(&text, terminal.paint(amber, "Template only · insert the full tested URL before replay"))
		}
		fmt.Fprintln(&text, terminal.operationJSON(string(payload)))
	} else {
		fmt.Fprintln(&text, terminal.paint(amber, t.model.Summary))
	}
	for i := range report.Attempts {
		a := &report.Attempts[i]
		if a.Command == "" || a.Superseded || a.Outcome != "success" || a.Operation == nil || !safeDiscoveryCopyOperation(*a.Operation) {
			a.Operation = nil
		}
		a.Command = ""
	}
	path, err := (discoveryHistory{Started: t.started, Events: t.history, Report: report}).save()
	if err != nil {
		fmt.Fprintln(&text)
		fmt.Fprintln(&text, terminal.paint(amber, "Could not save discovery report"))
	} else {
		fmt.Fprintln(&text)
		fmt.Fprintln(&text, terminal.paint("1;36", "Report:"), safeLabel(path))
	}
	_, err = io.WriteString(out, text.String())
	return err
}
