// Run beside a trusted service in the same Docker network namespace.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	service := flag.String("service", "http://127.0.0.1:3030", "trusted service in the same network namespace")
	flag.Parse()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<main>pear orchard</main>") }))
	defer fixture.Close()
	payload, err := json.Marshal(map[string]string{"url": fixture.URL, "contains": "pear", "matches": "orchard"})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 31*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, *service+"/discover", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("discovery HTTP %d", response.StatusCode)
	}
	var result struct {
		Proxies []string `json:"proxies"`
		Direct  bool     `json:"direct"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}
