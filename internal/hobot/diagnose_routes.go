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

func diagnosticRoutes(c diagnoseConfiguration, routes proxyRoutes) ([]string, error) {
	if c.ProxyLimit == nil {
		return nil, nil
	}
	names := make([]string, 0, len(routes.endpoints))
	for name := range routes.endpoints {
		names = append(names, name)
	}
	sort.Strings(names)
	selected := make([]string, 0, *c.ProxyLimit+1)
	seen := make(map[string]bool)
	for _, name := range names {
		endpoint := routes.endpoints[name].String()
		if !seen[endpoint] && len(selected) < *c.ProxyLimit {
			selected = append(selected, name)
			seen[endpoint] = true
		}
	}
	if c.DirectLast {
		selected = append(selected, "")
	}
	if len(selected) == 0 {
		return nil, errors.New("diagnose proxy selection is empty; direct is not permitted")
	}
	return selected, nil
}
