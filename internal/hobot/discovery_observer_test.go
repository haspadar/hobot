package hobot

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type discoveryRecorder struct {
	mu     sync.Mutex
	events []discoveryEvent
}

func (s *discoveryRecorder) observe(event discoveryEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
}
func TestDiscoveryObserverTracksEligibleAttempts(t *testing.T) {
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "pear") }))
	defer source.Close()
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	routes, err := (proxyConfig{Proxies: map[string]string{"auth": "http://name:secret@127.0.0.1:1", "down": dead.URL}}).routes()
	if err != nil {
		t.Fatal(err)
	}
	browser := newDiagnosticBrowserFetcher(filepath.Join(t.TempDir(), "missing"))
	defer browser.Close()
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	recorder := &discoveryRecorder{}
	run := diagnosticRun{observer: recorder, routes: routes, browser: browser, fingerprints: fingerprints, budget: time.Second}
	report := run.discoverRoutes(t.Context(), source.URL, nil, requestDefaults{TimeoutMS: 1000}, []string{"auth", "down", ""}, map[string]string{"User-Agent": "Fixture/1"})
	started, finished, total := 0, 0, 0
	for _, event := range recorder.events {
		switch e := event.(type) {
		case discoveryAttemptStarted:
			started++
		case discoveryAttemptFinished:
			finished++
		case discoveryPlan:
			total = e.total
		}
	}
	if started != 5 || finished != 5 || total != 5 || len(report.Attempts) != 5 {
		t.Fatalf("started=%d finished=%d total=%d report=%d", started, finished, total, len(report.Attempts))
	}
}
