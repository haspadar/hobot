// Run against native local Hobot; all target traffic stays on loopback.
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
	api := flag.String("api", "http://127.0.0.1:3030/fetch", "native local Hobot endpoint")
	flag.Parse()
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/warm":
			_, _ = io.WriteString(w, "warm")
		case "/card", "/empty":
			calls.Add(1)
			w.Header().Set("X-Fixture", "optional-render")
			_, _ = io.WriteString(w, `<main>General</main>`)
			if r.URL.Path == "/card" {
				_, _ = io.WriteString(w, `<script>addEventListener('DOMContentLoaded',()=>setTimeout(()=>{const block=document.createElement('section');block.id='optional';block.textContent='Late review';document.body.append(block)},800))</script>`)
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer target.Close()
	client := &http.Client{Timeout: 15 * time.Second}
	if _, err := fetch(client, *api, map[string]any{"mode": "browser", "request": map[string]string{"url": target.URL + "/warm"}, "timeout_ms": 10000}); err != nil {
		return err
	}
	var output []map[string]any
	for _, test := range []struct {
		path       string
		wait, late bool
	}{
		{"/card", false, false}, {"/card", true, true}, {"/empty", true, false},
	} {
		operation := map[string]any{"mode": "browser", "wait_until": "domcontentloaded", "request": map[string]string{"url": target.URL + test.path}, "timeout_ms": 5000, "result": map[string]string{"type": "html"}}
		if test.wait {
			operation["steps"] = []map[string]any{{"action": "wait", "duration_ms": 1200}}
		}
		result, err := fetch(client, *api, operation)
		if err != nil {
			return err
		}
		if result.Status != 200 || result.Headers.Get("X-Fixture") != "optional-render" || !strings.Contains(result.Body, ">General</main>") || strings.Contains(result.Body, `<section id="optional">Late review</section>`) != test.late {
			return fmt.Errorf("карточка %s wait=%v: %+v", test.path, test.wait, result)
		}
		output = append(output, map[string]any{"operation": operation, "поздний_блок": test.late})
	}
	if calls.Load() != 3 {
		return fmt.Errorf("начальных GET=%d, ожидалось 3", calls.Load())
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"проверки": output, "начальных_GET": calls.Load()})
}

type result struct {
	Status  int
	Headers http.Header
	Body    string
}

func fetch(client *http.Client, api string, operation map[string]any) (result, error) {
	data, err := json.Marshal(operation)
	if err != nil {
		return result{}, err
	}
	response, err := client.Post(api, "application/json", bytes.NewReader(data))
	if err != nil {
		return result{}, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return result{}, err
	}
	if response.StatusCode != 200 {
		return result{}, fmt.Errorf("API HTTP=%d %s", response.StatusCode, body)
	}
	var value result
	err = json.Unmarshal(body, &value)
	return value, err
}
