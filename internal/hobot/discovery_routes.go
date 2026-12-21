package hobot

import (
	"fmt"
	"strings"
)

// discoveryRoutes owns stable presentation identities, never network decisions.
type discoveryRoutes struct {
	proxies map[string]int
	solvers map[string]int
}

func discoveryMethod(method string) string {
	switch method {
	case "plain":
		return "HTTP"
	case "tls_fingerprint":
		return "TLS profile"
	case "flaresolverr":
		return "Solver"
	case "cloudflare":
		return "HTTP + Solver"
	case "cloudflare_tls":
		return "TLS + Solver"
	case "browser":
		return "Chromium headless"
	case "browser_headed":
		return "Chromium headed"
	default:
		return "Unknown"
	}
}
func (r *discoveryRoutes) proxy(route string) string {
	if r.proxies == nil {
		r.proxies = make(map[string]int)
	}
	if r.proxies[route] == 0 {
		r.proxies[route] = len(r.proxies) + 1
	}
	return fmt.Sprintf("proxy %d", r.proxies[route])
}
func (r *discoveryRoutes) label(item discoveryAttempt) string {
	if item.Route == "direct" {
		return "direct"
	}
	proxy, solver := splitDiscoveryRoute(item.Route)
	var parts []string
	if proxy != "" {
		parts = append(parts, r.proxy(proxy))
	}
	if solver != "" {
		parts = append(parts, r.solverLabel(solver))
	}
	if len(parts) == 0 {
		return item.Route
	}
	return strings.Join(parts, " + ")
}

// splitDiscoveryRoute separates a combined "proxy:<name> solver:<name>" route.
// The proxy part is empty for direct solver attempts; the solver part is empty
// for ordinary proxy or direct attempts.
func splitDiscoveryRoute(route string) (proxy, solver string) {
	if rest, ok := strings.CutPrefix(route, "proxy:"); ok {
		if space := strings.Index(rest, " "); space >= 0 {
			return "proxy:" + rest[:space], rest[space+1:]
		}
		return route, ""
	}
	return "", route
}

func (r *discoveryRoutes) solverLabel(solver string) string {
	name := strings.TrimPrefix(solver, "solver:")
	switch strings.ToLower(name) {
	case "flaresolverr", "solver-owned":
		return "FlareSolverr"
	case "byparr":
		return "Byparr"
	}
	if r.solvers == nil {
		r.solvers = make(map[string]int)
	}
	if r.solvers[solver] == 0 {
		r.solvers[solver] = len(r.solvers) + 1
	}
	return fmt.Sprintf("solver %d", r.solvers[solver])
}

var discoveryMethodExplanations = map[string]string{
	"plain":           "Method: HTTP request with captured Chromium headers",
	"tls_fingerprint": "Method: HTTP request with a browser TLS profile",
	"browser":         "Method: Headless Chromium navigation",
	"browser_headed":  "Method: Headed Chromium navigation",
	"cloudflare_tls":  "Method: Solver with a browser TLS profile",
	"cloudflare":      "Method: Cloudflare solver used for this HTTP request",
	"flaresolverr":    "Method: Cloudflare solver used for this HTTP request",
}

func (r *discoveryRoutes) details(item discoveryAttempt) []string {
	details := []string{discoveryMethodExplanations[item.Method], "Route: " + r.label(item)}
	if proxy, _ := splitDiscoveryRoute(item.Route); strings.HasPrefix(proxy, "proxy:") {
		details = append(details, "Proxy alias: "+safeLabel(strings.TrimPrefix(proxy, "proxy:")))
	}
	return details
}
