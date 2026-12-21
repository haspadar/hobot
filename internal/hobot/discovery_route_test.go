package hobot

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestDiscoveryPlainProxySelection(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "source")
	}))
	defer source.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "denied", http.StatusForbidden)
	}))
	defer proxy.Close()
	named := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "busy", http.StatusTooManyRequests)
	}))
	defer named.Close()
	routes, err := (proxyConfig{Proxies: map[string]string{"east": named.URL}}).routes()
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	// Model the environment selector without Go's process-wide cache and loopback exemption.
	original := http.DefaultTransport
	standard, ok := original.(*http.Transport)
	if !ok {
		t.Fatal("expected standard transport")
	}
	transport := standard.Clone()
	transport.Proxy = func(req *http.Request) (*url.URL, error) {
		if req.URL.Path == "/excluded" {
			return nil, nil
		}
		return endpoint, nil
	}
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = original; transport.CloseIdleConnections() }()
	for _, tc := range []struct {
		name, path, route string
		status            int
		outcome           string
	}{
		{"environment", "/page", "", 403, "refusal"},
		{"excluded", "/excluded", "", 200, "success"},
		{"named", "/page", "east", 429, "source_status"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, op := discoveryOperation("plain", tc.route, source.URL+tc.path)
			op.TimeoutMS = 2000
			report := (diagnosticRun{routes: routes}).discoverStage(t.Context(), "plain", "plain", op, nil, diagnosticSolver{})
			if len(report.Attempts) != 1 {
				t.Fatal(report)
			}
			got := report.Attempts[0]
			if got.SourceStatus != tc.status || got.Outcome != tc.outcome || (got.Operation != nil) != (tc.outcome == "success") {
				t.Fatalf("unexpected attempt: %+v", got)
			}
		})
	}
}
