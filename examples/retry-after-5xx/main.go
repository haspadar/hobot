// Run against a native local Hobot server; all upstream traffic stays on loopback.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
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
	api := flag.String("api", "http://127.0.0.1:3030/fetch", "local Hobot fetch endpoint")
	flag.Parse()
	var mu sync.Mutex
	var arrivals []time.Time
	var notBefore time.Time
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method != "GET" || r.URL.RequestURI() != "/catalog?city=all" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		arrivals = append(arrivals, time.Now())
		if len(arrivals) == 1 {
			notBefore = time.Now().Add(time.Second)
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, "maintenance")
			return
		}
		_, _ = io.WriteString(w, "catalog")
	}))
	defer target.Close()
	var starts atomic.Int32
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		starts.Add(1)
		if r.URL.RequestURI() != "/start?cursor=pear" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, strings.Replace(target.URL, "127.0.0.1", "localhost", 1)+"/catalog?city=all", http.StatusFound)
	}))
	defer source.Close()
	operation := map[string]any{
		"request": map[string]string{"url": source.URL + "/start?cursor=pear"},
		"retry_policy": map[string]any{
			"attempts": 2, "backoff_ms": 100, "max_backoff_ms": 100,
			"statuses": []int{503}, "retry_after_5xx": true,
			"redirect_hosts": []string{"127.0.0.1", "localhost"},
		},
		"attempt_timeout_ms": 1000, "overall_timeout_ms": 5000,
	}
	data, err := json.Marshal(operation)
	if err != nil {
		return err
	}
	// Exactly one API call; Hobot owns the redirect chain and every retry.
	client := &http.Client{Timeout: 6 * time.Second}
	response, err := client.Post(*api, "application/json", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	var result struct {
		Status int    `json:"status"`
		Body   string `json:"body"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	if response.StatusCode != 200 || result.Status != 200 || result.Body != "catalog" || starts.Load() != 2 || len(arrivals) != 2 {
		return fmt.Errorf("API=%d результат=%+v исходных запросов=%d конечных запросов=%d", response.StatusCode, result, starts.Load(), len(arrivals))
	}
	if arrivals[1].Before(notBefore) {
		return fmt.Errorf("повтор раньше Retry-After: %v < %v", arrivals[1], notBefore)
	}
	fmt.Printf("Один вызов API: две цепочки редиректов, 503 → 200, пауза %v\n", arrivals[1].Sub(arrivals[0]))
	return nil
}
