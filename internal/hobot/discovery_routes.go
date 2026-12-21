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
	if strings.HasPrefix(item.Route, "proxy:") {
		return r.proxy(item.Route)
	}
	if item.Route == "direct" {
		return "direct"
	}
	name := strings.TrimPrefix(item.Route, "solver:")
	switch strings.ToLower(name) {
	case "flaresolverr", "solver-owned":
		return "FlareSolverr"
	case "byparr":
		return "Byparr"
	}
	if r.solvers == nil {
		r.solvers = make(map[string]int)
	}
	if r.solvers[item.Route] == 0 {
		r.solvers[item.Route] = len(r.solvers) + 1
	}
	return fmt.Sprintf("solver %d", r.solvers[item.Route])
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
	if strings.HasPrefix(item.Route, "proxy:") {
		details = append(details, "Proxy alias: "+safeLabel(strings.TrimPrefix(item.Route, "proxy:")))
	}
	return details
}
