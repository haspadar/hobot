package hobot

import (
	"context"
	"fmt"
	"io"
)

// discoveryOutput defines the complete presentation policy in one place.
// Execution receives only the selected observer, independent of output mode.
type discoveryOutput struct {
	writer    io.Writer
	json      bool
	verbosity int
	autoExit  bool
}

type discoveryPresentation struct {
	output   discoveryOutput
	observer discoveryObserver
	tree     *discoveryTree
	terminal *discoveryTerminal
}

func (o discoveryOutput) start(rawURL string, cancel func()) (discoveryPresentation, error) {
	p := discoveryPresentation{output: o}
	var err error
	if !o.json && o.verbosity == 0 {
		p.tree, err = startDiscoveryTree(o.writer, cancel)
		if err != nil {
			return p, fmt.Errorf("start discovery terminal: %w", err)
		}
	}
	if p.tree != nil {
		p.observer = p.tree
	} else {
		p.terminal = newDiscoveryTerminal(rawURL, o)
		if p.terminal != nil {
			p.observer = p.terminal
		}
	}
	return p, nil
}

func (p discoveryPresentation) close() {
	if p.tree != nil {
		p.tree.view.Close()
		p.tree.replays.close()
	}
}

func (p discoveryPresentation) finish(report discoveryReport, ctx context.Context) error {
	switch {
	case p.tree != nil:
		return p.tree.finish(p.output.writer, report, p.output.autoExit, ctx)
	case p.terminal != nil:
		return p.terminal.finish(report)
	case p.output.json || p.output.verbosity >= 2:
		return writeDiscoveryReport(p.output.writer, report, p.output.json)
	default:
		return writeDiscoverySummary(p.output.writer, report)
	}
}
