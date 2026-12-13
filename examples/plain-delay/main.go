// Demonstrates library, HTTP and CLI calls using loopback targets only.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"time"

	"github.com/haspadar/hobot/internal/hobot"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); _, _ = io.WriteString(w, "local proof") }))
	defer target.Close()
	const delayMS = 40
	// Internal Go embedding: callers supply normalized Requests and their context budget.
	operation := hobot.Operation{Mode: "plain", DelayBeforeMS: delayMS, Requests: []hobot.Request{{Method: http.MethodGet, URL: target.URL}}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	result, err := (&hobot.PlainFetcher{}).Fetch(ctx, operation)
	if err != nil || result.Status != 200 || result.Body != "local proof" || time.Since(start) < delayMS*time.Millisecond {
		return fmt.Errorf("библиотека: result=%+v error=%v", result, err)
	}
	// The HTTP adapter decodes and validates the normal wire contract.
	api := httptest.NewServer(&hobot.FetchHandler{Plain: &hobot.PlainFetcher{}})
	defer api.Close()
	wire := map[string]any{"mode": "plain", "delay_before_ms": delayMS, "timeout_ms": 1000, "retry": false, "request": map[string]string{"url": target.URL}}
	data, err := json.Marshal(wire)
	if err != nil {
		return err
	}
	start = time.Now()
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Post(api.URL+"/fetch", "application/json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return err
	}
	if response.StatusCode != 200 || result.Status != 200 || result.Body != "local proof" || time.Since(start) < delayMS*time.Millisecond {
		return fmt.Errorf("HTTP API: HTTP=%d result=%+v", response.StatusCode, result)
	}
	// Run is the same command dispatcher used by cmd/hobot; output is the raw body.
	start = time.Now()
	if status := hobot.Run([]string{"fetch", "--delay-before-ms=40", "--timeout-ms=1000", target.URL}); status != 0 {
		return fmt.Errorf("CLI: код=%d", status)
	}
	fmt.Println()
	if time.Since(start) < delayMS*time.Millisecond || calls.Load() != 3 {
		return fmt.Errorf("пауза CLI или число вызовов: %d", calls.Load())
	}
	fmt.Println("Библиотека, HTTP API и CLI: проверены три локальных вызова с паузой 40 мс")
	return nil
}
