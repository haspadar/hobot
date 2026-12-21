package hobot

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTransportSolverSingleDocument(t *testing.T) {
	valid := `{"status":"ok","solution":{"userAgent":"ua","cookies":[{"name":"cf_clearance","value":"x"}]}}`
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{{"valid", valid + "\n", true}, {"exact limit", valid + strings.Repeat(" ", maxSolverResponse-len(valid)), true}, {"junk", valid + "!", false}, {"second", valid + "{}", false}, {"truncated", valid[:len(valid)-1], false}, {"oversize", valid + strings.Repeat(" ", maxSolverResponse), false}} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, tc.body) }))
			defer upstream.Close()
			_, err := newFlareSolverr(upstream.URL, time.Second).Solve(t.Context(), "https://example.invalid/?secret=marker", nil)
			if (err == nil) != tc.valid {
				t.Fatalf("error=%v valid=%v", err, tc.valid)
			}
		})
	}
}
