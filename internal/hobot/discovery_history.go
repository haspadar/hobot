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
)

// Record bounded event descriptions, never raw errors, credentials or response bodies.
func (t *discoveryTree) debug(command, result string) {
	t.history = append(t.history, fmt.Sprintf("%.1fs  %s  %s", time.Since(t.started).Seconds(), command, result))
}

// The configured order breaks ties between solvers and between equivalent routes.
func preferredDiscoveryAttempt(items []discoveryAttempt) int {
	best, cost := -1, 16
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
		case "browser":
			rank = 3
		default:
			continue
		}
		if a.Operation.Proxy == "" {
			rank += 4
		}
		// A redacted URL can describe a template, never a runnable operation.
		if a.Command == "" {
			rank += 8
		}
		if rank < cost {
			best, cost = i, rank
		}
	}
	return best
}

type discoveryHistory struct {
	Started time.Time       `json:"started"`
	Events  []string        `json:"events"`
	Report  discoveryReport `json:"report"`
}

func (h discoveryHistory) save() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "hobot")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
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
	path := filepath.Join(dir, "discover-latest.json")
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

func (t *discoveryTree) printResults(out io.Writer, report discoveryReport) error {
	var text strings.Builder
	terminal := discoveryTerminal{color: os.Getenv("NO_COLOR") == ""}
	report.Attempts = append([]discoveryAttempt(nil), report.Attempts...)
	best := preferredDiscoveryAttempt(report.Attempts)
	report.Method, report.Operation = "", nil
	if best >= 0 {
		item := report.Attempts[best]
		selected := *item.Operation
		report.Method = item.Method
		report.URLRedacted = item.Command == ""
		if report.URLRedacted {
			request := *selected.Request
			request.URL = "REPLACE_WITH_TESTED_URL"
			selected.Request = &request
		} else {
			report.Operation = &selected
		}
		payload, err := json.MarshalIndent(selected, "", "  ")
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
