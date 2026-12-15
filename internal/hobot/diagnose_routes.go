package hobot

import (
	"context"
	"errors"
	"net"
	"net/url"
	"sort"
)

var errDiagnosticProxyUnavailable = errors.New("diagnostic proxy connection unavailable")

// Only a failure dialing the proxy itself permits another route. A tunnel,
// TLS, source or body failure is deliberately not enough evidence.
func diagnosticProxyDial(endpoint *url.URL) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err != nil {
			host, _, splitErr := net.SplitHostPort(address)
			if splitErr == nil && host == endpoint.Hostname() {
				return nil, errors.Join(errDiagnosticProxyUnavailable, err)
			}
		}
		return conn, err
	}
}

func diagnosticCandidates(routes proxyRoutes) []string {
	names := make([]string, 0, len(routes.endpoints))
	for name := range routes.endpoints {
		names = append(names, name)
	}
	sort.Strings(names)
	seen := make(map[string]bool)
	unique := names[:0]
	for _, name := range names {
		key := routes.endpoints[name].String()
		if !seen[key] {
			unique = append(unique, name)
			seen[key] = true
		}
	}
	return unique
}

func (r diagnosticRun) availableRoutes(ctx context.Context) (selected, unavailable []string) {
	policy := r.discoveryPolicy
	if r.terminal != nil {
		r.terminal.step(1, "Check proxies")
	}
	if policy.ProxyLimit == nil {
		if r.terminal != nil && r.terminal.verbosity == 0 {
			r.terminal.probes(0)(nil, nil)
		}
		if r.terminal != nil && r.terminal.verbosity >= 2 {
			r.terminal.write("    %s\n\n", r.terminal.paint(muted, "Skipped · direct only"))
		}
		return []string{""}, nil
	}
	names := diagnosticCandidates(r.routes)
	if r.terminal != nil {
		finish := r.terminal.probes(len(names))
		defer func() {
			if ctx.Err() == nil {
				finish(selected, unavailable)
			} else {
				finish(nil, nil)
			}
		}()
	}
	ready := probeCandidates(ctx, names, r.routes.endpoints)
	if ctx.Err() != nil {
		return nil, nil
	}
	for i, name := range names {
		if !ready[i] {
			unavailable = append(unavailable, name)
		} else if len(selected) < *policy.ProxyLimit {
			selected = append(selected, name)
		}
	}
	if policy.DirectLast {
		selected = append(selected, "")
	}
	return selected, unavailable
}
