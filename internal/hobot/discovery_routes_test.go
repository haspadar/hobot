package hobot

import (
	"strings"
	"testing"
)

func TestDiscoveryRouteNumbersSurviveSkippedStages(t *testing.T) {
	var routes discoveryRoutes
	routes.proxy("proxy:pear")
	routes.proxy("proxy:lime")
	for _, method := range []string{"plain", "tls_fingerprint", "browser"} {
		if got := routes.label(discoveryAttempt{Method: method, Route: "proxy:lime"}); got != "proxy 2" {
			t.Fatalf("%s: %s", method, got)
		}
	}
}
func TestDiscoverySafeSolverNames(t *testing.T) {
	var routes discoveryRoutes
	for _, tc := range []struct{ route, want string }{
		{"solver:FlareSolverr", "FlareSolverr"}, {"solver:byparr", "Byparr"}, {"solver:https://secret.invalid/password", "solver 1"}, {"solver:" + strings.Repeat("long", 20), "solver 2"},
	} {
		if got := routes.label(discoveryAttempt{Route: tc.route}); got != tc.want {
			t.Errorf("got %q want %q", got, tc.want)
		}
	}
}
func TestDiscoveryFriendlyMethods(t *testing.T) {
	for _, tc := range []struct{ method, want string }{{"plain", "HTTP"}, {"tls_fingerprint", "TLS profile"}, {"cloudflare", "HTTP + Solver"}, {"cloudflare_tls", "TLS + Solver"}, {"browser", "Chromium headless"}, {"browser_headed", "Chromium headed"}} {
		if got := discoveryMethod(tc.method); got != tc.want {
			t.Errorf("got %q want %q", got, tc.want)
		}
	}
}
