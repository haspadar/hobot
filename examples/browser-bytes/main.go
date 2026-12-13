// Run against native local Hobot; every source request stays on loopback.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/png"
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
	size := flag.Int("size", 6<<20, "source bytes for the successful large response")
	limit := flag.Int("limit", 104857600, "expected server browser-base64-limit")
	oversized := flag.Int("oversized-body", 0, "send this many chunked bytes for the over-limit case (zero sends limit+1 with Content-Length)")
	flag.Parse()
	if *size < 1 || *limit < 1 || *oversized < 0 || (*oversized > 0 && *oversized <= *limit) {
		return fmt.Errorf("invalid fixture sizes")
	}

	var largeBytes atomic.Int64
	var pixel bytes.Buffer
	if err := png.Encode(&pixel, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		return err
	}
	sized := make([]byte, *size)
	if *size < pixel.Len() {
		return fmt.Errorf("size must fit the PNG fixture")
	}
	copy(sized, pixel.Bytes())
	invalid := []byte{0xff, 0xfe, 0, 0xc3, 0x28, 0x80}
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(204)
			return
		}
		calls.Add(1)
		w.Header().Set("X-Fixture", r.URL.Path)
		w.Header().Set("Content-Type", "text/plain")
		switch r.URL.Path {
		case "/pixel":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pixel.Bytes())
		case "/bytes":
			_, _ = w.Write(invalid)
		case "/refusal":
			w.WriteHeader(403)
			_, _ = io.WriteString(w, "refused")
		case "/challenge":
			w.Header().Set("Cf-Mitigated", "challenge")
			_, _ = io.WriteString(w, "challenge")
		case "/sized":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(sized)
		case "/large":
			count := *oversized
			if count == 0 {
				count = *limit + 1
				w.Header().Set("Content-Length", fmt.Sprint(count))
			}
			chunk := strings.Repeat(" ", 64<<10)
			for count > 0 {
				n, err := io.WriteString(w, chunk[:min(len(chunk), count)])
				largeBytes.Add(int64(n))
				count -= n
				if err != nil {
					break
				}
			}
		case "/cut":
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, "cut")
		default:
			w.WriteHeader(404)
		}
	}))
	defer target.Close()
	client := &http.Client{Timeout: 40 * time.Second}
	for _, tc := range []struct {
		path        string
		status, api int
		data        []byte
		encoded     bool
	}{
		{"/pixel", 200, 200, pixel.Bytes(), true},
		{"/bytes", 200, 200, invalid, true},
		{"/sized", 200, 200, sized, true},
		{"/refusal", 403, 200, nil, false},
		{"/challenge", 200, 200, nil, false},
		{"/large", 0, 502, nil, false},
		{"/cut", 0, 502, nil, false},
	} {
		operation := map[string]any{"mode": "browser", "body_encoding": "base64", "timeout_ms": 30000, "request": map[string]string{"url": target.URL + tc.path}}
		data, err := json.Marshal(operation)
		if err != nil {
			return err
		}
		response, err := client.Post(*api, "application/json", bytes.NewReader(data))
		if err != nil {
			return err
		}
		raw, readErr := io.ReadAll(io.LimitReader(response.Body, int64(*limit)*2+(1<<20)))
		_ = response.Body.Close()
		if readErr != nil {
			return readErr
		}
		if response.StatusCode != tc.api {
			return fmt.Errorf("%s: API HTTP=%d body=%s", tc.path, response.StatusCode, raw)
		}
		var result struct {
			Status       int
			Headers      http.Header
			Body         string
			BodyEncoding string `json:"body_encoding"`
			Error        string
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return err
		}
		if tc.api != 200 {
			if result.Error == "" || bytes.Contains(raw, []byte(`"body"`)) {
				return fmt.Errorf("%s: partial or missing error: %s", tc.path, raw)
			}
		} else {
			if result.Status != tc.status || result.Headers.Get("X-Fixture") != tc.path {
				return fmt.Errorf("%s: metadata: %s", tc.path, raw)
			}
			if tc.encoded {
				decoded, err := base64.StdEncoding.DecodeString(result.Body)
				if err != nil || !bytes.Equal(decoded, tc.data) || result.BodyEncoding != "base64" {
					return fmt.Errorf("%s: bytes differ: %v", tc.path, err)
				}
			} else if result.Body != "" || result.BodyEncoding != "" {
				return fmt.Errorf("%s: refusal body leaked", tc.path)
			}
		}
		fmt.Printf("Проверка %s: API HTTP %d, байт %d\n", tc.path, response.StatusCode, len(tc.data))
	}
	if calls.Load() != 7 {
		return fmt.Errorf("целевых GET %d, ожидалось 7", calls.Load())
	}
	fmt.Printf("Предел %d, отправлено для превышения %d байт\n", *limit, largeBytes.Load())
	return nil
}
