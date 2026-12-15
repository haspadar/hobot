// Run from the repository root; only controlled loopback HTTP fixtures are used.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync/atomic"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	binary := flag.String("hobot", "/tmp/hobot", "path to the built Hobot binary")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, configured := range []bool{false, true} {
		if err := exercise(ctx, *binary, configured); err != nil {
			return err
		}
	}
	return nil
}
func exercise(ctx context.Context, binary string, configured bool) error {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path == "/refusal" {
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(503)
	}))
	defer target.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		return err
	}
	args := []string{"serve", "--addr", address}
	if configured {
		args = append(args, "--config", "examples/host-circuit/override.json")
	}
	command := exec.CommandContext(ctx, binary, args...)
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		return err
	}
	defer func() { _ = command.Process.Kill(); _ = command.Wait() }()
	client := &http.Client{Timeout: 5 * time.Second}
	api := "http://" + address
	if err := waitReady(ctx, client, api); err != nil {
		return err
	}
	threshold := 3
	if configured {
		threshold = 5
	}
	for range 3 {
		if err := post(client, api, target.URL+"/temporary", 200, 503); err != nil {
			return err
		}
	}
	if !configured {
		if err := post(client, api, target.URL+"/refusal", 503, 0); err != nil {
			return err
		}
		if calls.Load() != 3 {
			return fmt.Errorf("default: fixture received %d calls instead of 3", calls.Load())
		}
		fmt.Println("Default 3/30s: three final 503s, fourth operation returns service503 without calling the fixture")
		return nil
	}
	if err := post(client, api, target.URL+"/refusal", 200, 403); err != nil {
		return err
	}
	for range threshold {
		if err := post(client, api, target.URL+"/temporary", 200, 503); err != nil {
			return err
		}
	}
	if err := post(client, api, target.URL+"/refusal", 503, 0); err != nil {
		return err
	}
	if calls.Load() != 9 {
		return fmt.Errorf("override: fixture received %d calls instead of 9", calls.Load())
	}
	fmt.Println("Override 5/30s: after three failures, 403 reached the fixture and reset the series; then five final 503s, sixth operation returns service503")
	return nil
}
func waitReady(ctx context.Context, client *http.Client, api string) error {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		response, err := client.Get(api)
		if err == nil {
			_ = response.Body.Close()
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
	return errors.New("local Hobot did not start")
}
func post(client *http.Client, api, target string, wantAPI, wantStatus int) error {
	// Disable the extra request attempt so counts represent final operations exactly.
	payload := fmt.Sprintf(`{"retry":false,"request":{"url":%q}}`, target)
	response, err := client.Post(api+"/fetch", "application/json", bytes.NewBufferString(payload))
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	var result struct {
		Status int    `json:"status"`
		Error  string `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return err
	}
	if response.StatusCode != wantAPI || result.Status != wantStatus || (wantAPI == 503 && result.Error != "upstream circuit is open") {
		return fmt.Errorf("API=%d upstream=%d error=%q; expected API=%d upstream=%d", response.StatusCode, result.Status, result.Error, wantAPI, wantStatus)
	}
	return nil
}
