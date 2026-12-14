// Run from the repository root; all HTTP traffic stays on loopback.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"time"

	"github.com/haspadar/hobot/internal/hobot"
	"github.com/haspadar/hobot/internal/htmlextract"
)

//go:embed products.html
var source string

//go:embed expected.json
var expectedEnvelope []byte

//go:embed results.json
var selections json.RawMessage

func main() {
	browser := flag.Bool("browser", false, "also check the final DOM in Chromium")
	flag.Parse()
	if err := run(*browser); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(withBrowser bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var parsed map[string]struct {
		Schema htmlextract.Schema `json:"schema"`
	}
	if err := json.Unmarshal(selections, &parsed); err != nil {
		return err
	}
	document, err := htmlextract.Parse(ctx, source)
	if err != nil {
		return err
	}
	var fixture struct{ Results map[string]json.RawMessage }
	if err := json.Unmarshal(expectedEnvelope, &fixture); err != nil {
		return err
	}
	expected := fixture.Results["products"]
	actual, err := document.Read(ctx, parsed["products"].Schema)
	if err != nil {
		return err
	}
	if !equalJSON(actual, expected) {
		return fmt.Errorf("unexpected Go result: %s", actual)
	}
	// The offline handler intentionally has no configured fetchers.
	offline := httptest.NewServer(&hobot.FetchHandler{})
	defer offline.Close()
	if err := check(ctx, offline.URL+"/extract", map[string]any{"html": source, "results": selections}, expected); err != nil {
		return err
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, source)
	}))
	defer target.Close()
	transport := &http.Transport{Proxy: nil}
	defer transport.CloseIdleConnections()
	handler := &hobot.FetchHandler{Plain: &hobot.PlainFetcher{Transport: transport}}
	api := httptest.NewServer(handler)
	defer api.Close()
	operation := map[string]any{"request": map[string]string{"url": target.URL}, "results": selections, "timeout_ms": 30000}
	if err := check(ctx, api.URL+"/fetch", operation, expected); err != nil {
		return err
	}
	if withBrowser {
		browser := hobot.NewBrowserFetcher("", false)
		defer browser.Close()
		handler.Browser = browser
		operation["mode"] = "browser"
		operation["steps"] = []map[string]string{{"action": "wait_for", "selector": ".product h2"}}
		if err := check(ctx, api.URL+"/fetch", operation, expected); err != nil {
			return err
		}
	}
	fmt.Println("Verified Go, offline HTTP and plain HTTP; browser:", withBrowser)
	fmt.Println(string(expected))
	return nil
}

func check(ctx context.Context, url string, operation any, expected json.RawMessage) error {
	wire, err := json.Marshal(operation)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(wire))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	transport := &http.Transport{Proxy: nil}
	defer transport.CloseIdleConnections()
	response, err := (&http.Client{Timeout: 30 * time.Second, Transport: transport}).Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	var result struct {
		Results map[string]json.RawMessage
		Body    *string
		Error   string
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return err
	}
	if response.StatusCode != 200 || result.Body != nil || !equalJSON(result.Results["products"], expected) {
		return fmt.Errorf("HTTP=%d result=%+v", response.StatusCode, result)
	}
	return nil
}

func equalJSON(a, b []byte) bool {
	var first, second bytes.Buffer
	if json.Compact(&first, a) != nil || json.Compact(&second, b) != nil {
		return false
	}
	return bytes.Equal(first.Bytes(), second.Bytes())
}
