package hobot

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTransportCompressedProgress(t *testing.T) {
	for _, fingerprint := range []bool{false, true} {
		for _, stall := range []bool{false, true} {
			t.Run(fmt.Sprintf("fingerprint=%v/stall=%v", fingerprint, stall), func(t *testing.T) {
				var encoded bytes.Buffer
				writer := gzip.NewWriter(&encoded)
				writer.Name = strings.Repeat("n", 400)
				_, _ = io.WriteString(writer, "payload")
				if err := writer.Close(); err != nil {
					t.Fatal(err)
				}
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Encoding", "gzip")
					data := encoded.Bytes()
					for len(data) > 0 {
						n := min(50, len(data))
						_, _ = w.Write(data[:n])
						_ = http.NewResponseController(w).Flush()
						data = data[n:]
						delay := 20 * time.Millisecond
						if stall {
							delay = time.Second
						}
						if waitUntil(r.Context(), time.Now().Add(delay)) != nil {
							return
						}
					}
				}))
				defer upstream.Close()
				var transport http.RoundTripper
				if fingerprint {
					pool := newFingerprintPool()
					defer pool.close()
					var err error
					transport, err = pool.transport("chrome_154", nil)
					if err != nil {
						t.Fatal(err)
					}
				}
				for _, path := range []string{"service", "diagnostic"} {
					t.Run(path, func(t *testing.T) {
						ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
						defer cancel()
						request := Request{Method: "GET", URL: upstream.URL}
						var result Result
						var err error
						if path == "diagnostic" {
							pool := newFingerprintPool()
							defer pool.close()
							run := diagnosticRun{fingerprints: pool}
							op := Operation{Request: &request, IdleTimeoutMS: 150}
							if fingerprint {
								op.TLSFingerprint = "chrome_154"
							}
							result, err = run.fetch(ctx, diagnosticCase{Transport: "plain", Operation: op}, &diagnosticTrace{})
						} else {
							result, err = (&PlainFetcher{Transport: transport}).Fetch(ctx, Operation{IdleTimeoutMS: 150, Requests: []Request{request}})
						}
						if stall {
							if err == nil || !strings.Contains(err.Error(), "upstream idle timeout") {
								t.Fatalf("error=%v", err)
							}
							return
						}
						if err != nil || result.Body != "payload" {
							t.Fatalf("result=%+v error=%v", result, err)
						}
					})
				}
			})
		}
	}
}

func TestTransportManualEncodingSemantics(t *testing.T) {
	var encoded bytes.Buffer
	writer := gzip.NewWriter(&encoded)
	_, _ = io.WriteString(writer, "payload")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	for _, fingerprint := range []bool{false, true} {
		for _, idle := range []int{0, 500} {
			for _, setting := range []string{"auto", "manual", "identity", "range", "head"} {
				t.Run(fmt.Sprintf("%v/%d/%s", fingerprint, idle, setting), func(t *testing.T) {
					headers := map[string]string{}
					method := "GET"
					wantAccept := "gzip"
					if fingerprint {
						wantAccept = fingerprintAcceptEncoding
					}
					switch setting {
					case "manual":
						headers["Accept-Encoding"] = "gzip"
						wantAccept = "gzip"
					case "identity":
						headers["Accept-Encoding"] = "identity"
						wantAccept = "identity"
					case "range":
						headers["Range"] = "bytes=0-9"
						wantAccept = ""
					case "head":
						method = "HEAD"
						wantAccept = ""
					}
					upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.Header.Get("Accept-Encoding") != wantAccept {
							t.Errorf("Accept-Encoding=%q want=%q", r.Header.Get("Accept-Encoding"), wantAccept)
						}
						if setting != "head" {
							w.Header().Set("Content-Encoding", "gzip")
							_, _ = w.Write(encoded.Bytes())
						}
					}))
					defer upstream.Close()
					transport := http.DefaultTransport
					if fingerprint {
						pool := newFingerprintPool()
						defer pool.close()
						var err error
						transport, err = pool.transport("chrome_154", nil)
						if err != nil {
							t.Fatal(err)
						}
					}
					result, err := (&PlainFetcher{Transport: transport}).Fetch(t.Context(), Operation{IdleTimeoutMS: idle, Requests: []Request{{Method: method, URL: upstream.URL, Headers: headers}}})
					if err != nil {
						t.Fatal(err)
					}
					want := "payload"
					wantEncoding := ""
					if setting == "head" {
						want = ""
					} else if !fingerprint && setting != "auto" {
						want = encoded.String()
						wantEncoding = "gzip"
					}
					if result.Body != want || result.Headers.Get("Content-Encoding") != wantEncoding {
						t.Fatalf("body=%q encoding=%q", result.Body, result.Headers.Get("Content-Encoding"))
					}
				})
			}
		}
	}
}
