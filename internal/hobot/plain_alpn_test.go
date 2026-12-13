package hobot

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"sync/atomic"
	"testing"
)

func TestPlainPostALPN(t *testing.T) {
	for _, http2 := range []bool{false, true} {
		for _, warm := range []bool{false, true} {
			for _, readOnly := range []bool{false, true} {
				t.Run(fmt.Sprintf("http2=%t/warm=%t/readOnly=%t", http2, warm, readOnly), func(t *testing.T) {
					var posts atomic.Int32
					upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.Method == http.MethodPost {
							posts.Add(1)
							body, err := io.ReadAll(r.Body)
							if err != nil {
								t.Error(err)
							}
							if string(body) != "query=pear" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.Header.Get("Idempotency-Key") != "pear" {
								t.Errorf("request changed: %q %v", body, r.Header)
							}
						}
						_, _ = fmt.Fprintf(w, "%s %s %s", r.Method, r.Proto, r.TLS.NegotiatedProtocol)
					}))
					upstream.EnableHTTP2 = http2
					upstream.TLS = &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}
					if http2 {
						upstream.TLS.NextProtos = []string{"h2", "http/1.1"}
					}
					upstream.StartTLS()
					defer upstream.Close()
					roots := x509.NewCertPool()
					roots.AddCert(upstream.Certificate())
					standard, ok := http.DefaultTransport.(*http.Transport)
					if !ok {
						t.Fatal("default transport is not standard")
					}
					transport := standard.Clone()
					transport.Proxy = nil
					var verified atomic.Int32
					transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12, VerifyConnection: func(state tls.ConnectionState) error {
						verified.Add(1)
						if len(state.VerifiedChains) == 0 {
							return fmt.Errorf("missing verified chain")
						}
						return nil
					}}
					defer transport.CloseIdleConnections()
					fetcher := &PlainFetcher{Transport: transport}
					if warm {
						result, err := fetcher.Fetch(t.Context(), Operation{Mode: "plain", Requests: []Request{{Method: http.MethodGet, URL: upstream.URL}}})
						if err != nil {
							t.Fatal(err)
						}
						want := "GET HTTP/1.1 http/1.1"
						if http2 {
							want = "GET HTTP/2.0 h2"
						}
						if result.Body != want {
							t.Fatalf("GET=%q want=%q", result.Body, want)
						}
						t.Logf("GET: %s; ALPN transport: %v", result.Body, transport.TLSClientConfig.NextProtos)
					}
					before := slices.Clone(transport.TLSClientConfig.NextProtos)
					response := postOperation(t, &FetchHandler{Plain: retryFetcher{next: fetcher}}, fmt.Sprintf(`{"request":{"method":"POST","url":%q,"body":"query=pear","headers":{"Content-Type":"application/x-www-form-urlencoded","Idempotency-Key":"pear"}}%s}`, upstream.URL, alpnPolicyJSON(readOnly)))
					if response.Code != http.StatusOK {
						t.Fatalf("API=%d %s", response.Code, response.Body)
					}
					want := "POST HTTP/1.1 http/1.1"
					if http2 && !readOnly {
						want = "POST HTTP/2.0 h2"
					}
					if result := decodeResult(t, response); result.Body != want || posts.Load() != 1 {
						t.Fatalf("result=%+v POSTs=%d want=%q", result, posts.Load(), want)
					}
					if warm && !slices.Equal(before, transport.TLSClientConfig.NextProtos) {
						t.Fatalf("shared ALPN changed: %v -> %v", before, transport.TLSClientConfig.NextProtos)
					}
					if verified.Load() == 0 || transport.TLSClientConfig.RootCAs != roots || transport.TLSClientConfig.InsecureSkipVerify {
						t.Fatal("TLS verification settings changed")
					}
				})
			}
		}
	}
}

func TestPlainPostEnvironmentProxyALPN(t *testing.T) {
	// ProxyFromEnvironment caches process environment. Isolate that cache and all
	// synthetic proxy settings from the rest of the test suite.
	if os.Getenv("HOBOT_TEST_ALPN_PROXY") == "" {
		command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPlainPostEnvironmentProxyALPN$", "-test.v")
		command.Env = append(os.Environ(), "HOBOT_TEST_ALPN_PROXY=1")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("proxy subprocess: %v\n%s", err, output)
		}
		t.Logf("%s", output)
		return
	}
	var posts, connects atomic.Int32
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
			if r.ProtoMajor != 1 || r.TLS.NegotiatedProtocol == "h2" {
				t.Errorf("unexpected POST protocol: %s %s", r.Proto, r.TLS.NegotiatedProtocol)
			}
		}
		_, _ = io.WriteString(w, "pear")
	}))
	upstream.EnableHTTP2 = true
	upstream.StartTLS()
	defer upstream.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != "fixture.invalid:443" {
			t.Errorf("unexpected proxy request: %s %s", r.Method, r.Host)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		remote, err := net.Dial("tcp", upstream.Listener.Addr().String())
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer func() { _ = remote.Close() }()
		local, buffered, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = local.Close() }()
		connects.Add(1)
		_, _ = io.WriteString(local, "HTTP/1.1 200 Connection Established\r\n\r\n")
		done := make(chan struct{})
		go func() {
			_, _ = io.Copy(remote, buffered)
			_ = remote.Close()
			close(done)
		}()
		_, _ = io.Copy(local, remote)
		_ = local.Close()
		<-done
	}))
	defer proxy.Close()
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(key, proxy.URL)
	}
	for _, key := range []string{"NO_PROXY", "no_proxy", "REQUEST_METHOD"} {
		t.Setenv(key, "")
	}
	roots := x509.NewCertPool()
	roots.AddCert(upstream.Certificate())
	standard, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Fatal("default transport is not standard")
	}
	transport := standard.Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != proxy.Listener.Addr().String() {
			return nil, fmt.Errorf("non-loopback proxy dial rejected: %s", address)
		}
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	defer transport.CloseIdleConnections()
	fetcher := &PlainFetcher{Transport: transport}
	get, err := fetcher.Fetch(t.Context(), Operation{Mode: "plain", Requests: []Request{{Method: http.MethodGet, URL: "https://fixture.invalid"}}})
	if err != nil || get.Body != "pear" {
		t.Fatalf("GET: %+v %v", get, err)
	}
	response := postOperation(t, &FetchHandler{Plain: retryFetcher{next: fetcher}}, `{"request":{"method":"POST","url":"https://fixture.invalid","body":"query=pear","headers":{"Content-Type":"application/x-www-form-urlencoded"}}`+alpnPolicyJSON(true)+`}`)
	if response.Code != http.StatusOK || posts.Load() != 1 || connects.Load() != 2 {
		t.Fatalf("POST API=%d %s POSTs=%d CONNECTs=%d", response.Code, response.Body, posts.Load(), connects.Load())
	}
}

func TestPlainPostALPNRejectsUntrustedTLS(t *testing.T) {
	var posts atomic.Int32
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { posts.Add(1) }))
	upstream.EnableHTTP2 = true
	upstream.StartTLS()
	defer upstream.Close()
	standard, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Fatal("default transport is not standard")
	}
	transport := standard.Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{RootCAs: x509.NewCertPool(), MinVersion: tls.VersionTLS12}
	defer transport.CloseIdleConnections()
	_, err := (&PlainFetcher{Transport: transport}).Fetch(t.Context(), Operation{Mode: "plain", Requests: []Request{{Method: http.MethodPost, URL: upstream.URL}}, RetryPolicy: &RetryPolicy{ReadOnlyPost: true}})
	var invalid *tls.CertificateVerificationError
	if !errors.As(err, &invalid) || posts.Load() != 0 {
		t.Fatalf("error=%v POSTs=%d", err, posts.Load())
	}
}

func alpnPolicyJSON(readOnly bool) string {
	if readOnly {
		return `,"retry_policy":{"attempts":2,"backoff_ms":1,"read_only_post":true,"errors":[]}`
	}
	return ""
}
