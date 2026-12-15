package hobot

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func readExample(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPublishedPlans(t *testing.T) {
	for _, path := range []string{"../../skills/hobot/references/plan.json", "../../examples/diagnose/plan.json"} {
		t.Run(path, func(t *testing.T) {
			plan, err := readDiagnosticPlan(bytes.NewReader(readExample(t, path)))
			if err != nil {
				t.Fatal(err)
			}
			cases, err := plan.prepare(proxyRoutes{})
			if err != nil || len(cases) == 0 {
				t.Fatalf("invalid example plan: %v", err)
			}
		})
	}
}

func checkPublishedRequest(t *testing.T, endpoint string, data []byte) {
	t.Helper()
	if endpoint == "/fetch" {
		if _, err := decodeOperation(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		return
	}
	req := httptest.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	out := httptest.NewRecorder()
	(&FetchHandler{}).ServeHTTP(out, req)
	if out.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", out.Code, out.Body)
	}
}

func TestPublishedRequests(t *testing.T) {
	paths, err := filepath.Glob("../../examples/*/*request.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("missing request examples: %v", err)
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			endpoint := "/fetch"
			if filepath.Base(path) == "extract-request.json" {
				endpoint = "/extract"
			}
			checkPublishedRequest(t, endpoint, readExample(t, path))
		})
	}
}

func TestOpenAPIRequests(t *testing.T) {
	type example struct{ Value json.RawMessage }
	type media struct{ Examples map[string]example }
	type requestBody struct{ Content map[string]media }
	type operation struct{ RequestBody requestBody }
	var doc struct {
		Paths map[string]map[string]operation
	}
	if err := json.Unmarshal(readExample(t, "../../openapi.yaml"), &doc); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"/fetch", "/extract"} {
		examples := doc.Paths[endpoint]["post"].RequestBody.Content["application/json"].Examples
		if len(examples) == 0 {
			t.Fatalf("no request examples for %s", endpoint)
		}
		for name, item := range examples {
			t.Run(endpoint+"/"+name, func(t *testing.T) { checkPublishedRequest(t, endpoint, item.Value) })
		}
	}
}
