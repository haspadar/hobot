package hobot

import (
	"context"
	"errors"
	"net"
	"net/url"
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

func (r diagnosticRun) availableRoutes(ctx context.Context) (selected, unavailable []string) {
	policy := r.discoveryPolicy
	if policy.ProxyLimit == nil {
		r.observe(discoveryProbesStarted{})
		r.observe(discoveryProbesFinished{routes: []string{""}})
		return []string{""}, nil
	}
	names := distinctProxyNames(r.routes)
	r.observe(discoveryProbesStarted{total: len(names)})
	defer func() {
		e := discoveryProbesFinished{total: len(names)}
		if ctx.Err() == nil {
			e.routes, e.down = selected, unavailable
		}
		r.observe(e)
	}()
	ready := probeCandidates(ctx, names, r.routes.endpoints)
	if ctx.Err() != nil {
		return nil, nil
	}
	for i, name := range names {
		if !ready[i] {
			unavailable = append(unavailable, name)
		} else if *policy.ProxyLimit == 0 || len(selected) < *policy.ProxyLimit {
			selected = append(selected, name)
		}
	}
	if policy.DirectLast {
		selected = append(selected, "")
	}
	return selected, unavailable
}
