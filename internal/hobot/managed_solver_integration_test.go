package hobot

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Opt-in: Docker must be local and provide host.docker.internal (Docker Desktop).
// No third-party website is requested by this test.
func TestManagedSolversLocalPage(t *testing.T) {
	if os.Getenv("HOBOT_TEST_MANAGED_SOLVERS") != "1" {
		t.Skip("set HOBOT_TEST_MANAGED_SOLVERS=1 for real Docker solvers")
	}
	fixture := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Set-Cookie", "cf_clearance=fixture; Path=/")
		_, _ = io.WriteString(w, "<html><title>Local fixture</title><body>hobot-solver-fixture</body></html>")
	}))
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = fixture.Listener.Close()
	fixture.Listener = listener
	fixture.Start()
	defer fixture.Close()
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("fixture did not bind TCP")
	}
	target := "http://host.docker.internal:" + strconv.Itoa(address.Port) + "/"
	for _, alias := range []string{managedFlareSolverr, managedByparr} {
		t.Run(alias, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			endpoint, err := resolveSolverEndpoint(ctx, alias)
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := json.Marshal(solverRequest{Cmd: "request.get", URL: target, MaxTimeout: 60000})
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/v1", strings.NewReader(string(payload)))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", "application/json")
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = response.Body.Close() }()
			var result struct {
				Status   string
				Solution struct {
					Status              int
					Response, UserAgent string
				}
			}
			if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != 200 || result.Status != "ok" || result.Solution.Status != 200 || !strings.Contains(result.Solution.Response, "hobot-solver-fixture") || result.Solution.UserAgent == "" {
				t.Fatalf("unexpected local fixture result: %+v", result)
			}
		})
	}
}
