package hobot

import (
	"fmt"
	"io"
)

// discoveryReplays owns per-attempt persistence and safe permanent command data.
// The view only receives strings and never writes records during redraw or exit.
type discoveryReplays struct {
	store    discoveryReplayStore
	entries  []discoveryReplayEntry
	warnings map[string]bool
}
type discoveryReplayEntry struct {
	ordinal                  int
	method, command, warning string
}

func (r *discoveryReplays) close() { r.store.close() }
func (r *discoveryReplays) add(ordinal int, item discoveryAttempt) discoveryReplayEntry {
	if item.Outcome != "success" || item.SourceStatus != 200 || item.Operation == nil || item.Command == "" {
		return discoveryReplayEntry{}
	}
	id, err := r.store.saveMode(*item.Operation, item.replaySolver, item.replayHeaded)
	if err != nil {
		if r.warnings == nil {
			r.warnings = make(map[string]bool)
		}
		if !r.warnings[err.Error()] {
			entry := discoveryReplayEntry{warning: "Replay unavailable: " + err.Error()}
			r.entries = append(r.entries, entry)
			r.warnings[err.Error()] = true
			return entry
		}
		return discoveryReplayEntry{}
	}
	command := "hobot fetch --replay " + id
	entry := discoveryReplayEntry{ordinal: ordinal, method: safeLabel(item.Method), command: command}
	r.entries = append(r.entries, entry)
	return entry
}
func (r *discoveryReplays) write(out io.Writer, color bool) error {
	paint := &discoveryTerminal{color: color}
	if len(r.entries) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(out, "Replay commands (7 days)"); err != nil {
		return err
	}
	for _, e := range r.entries {
		if e.warning != "" {
			if _, err := fmt.Fprintln(out, paint.paint(amber, e.warning)); err != nil {
				return err
			}
			continue
		}
		label := fmt.Sprintf("# %3d  %s", e.ordinal, e.method)
		if _, err := fmt.Fprintf(out, "%s  %s\n", e.command, paint.paint("2;36", label)); err != nil {
			return err
		}
	}
	return nil
}
