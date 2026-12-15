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
	return exercise(ctx, *binary)
}
func exercise(ctx context.Context, binary string) error {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Length", "100")
		if r.URL.Path == "/refusal" {
			w.WriteHeader(403)
		}
		_, _ = w.Write([]byte("refused"))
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
	command := exec.CommandContext(ctx, binary, "serve", "--addr", address)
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
	for _, path := range []string{"/refusal", "/success"} {
		before := calls.Load()
		payload := fmt.Sprintf(`{"request":{"url":%q},"body_encoding":"base64"}`, target.URL+path)
		response, err := client.Post(api+"/fetch", "application/json", bytes.NewBufferString(payload))
		if err != nil {
			return err
		}
		var result struct {
			Status    int    `json:"status"`
			Body      string `json:"body"`
			BodyError struct {
				Code string `json:"code"`
			} `json:"body_error"`
			Error string `json:"error"`
		}
		decodeErr := json.NewDecoder(response.Body).Decode(&result)
		_ = response.Body.Close()
		if decodeErr != nil {
			return decodeErr
		}
		count := calls.Load() - before
		if path == "/refusal" {
			if response.StatusCode != 200 || result.Status != 403 || result.BodyError.Code != "incomplete_body" || result.Body != "" || count != 1 {
				return fmt.Errorf("refusal: API=%d result=%+v calls=%d", response.StatusCode, result, count)
			}
		} else if response.StatusCode != 502 || result.Error != "unexpected EOF" || result.Body != "" || count != 2 {
			return fmt.Errorf("incomplete 2xx: API=%d result=%+v calls=%d", response.StatusCode, result, count)
		}
		fmt.Printf("%s: API=%d upstream=%d body_error=%s error=%q calls=%d\n", path, response.StatusCode, result.Status, result.BodyError.Code, result.Error, count)
	}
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
