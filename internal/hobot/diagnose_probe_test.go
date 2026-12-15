package hobot

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDiscoveryOfflineFallback(t *testing.T) {
	browserExecutable(t)
	for _, allow := range []bool{false, true} {
		t.Run(map[bool]string{true: "allow", false: "deny"}[allow], func(t *testing.T) {
			var hits atomic.Int32
			source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.WriteHeader(http.StatusForbidden)
			}))
			defer source.Close()
			dead := httptest.NewServer(http.NotFoundHandler())
			dead.Close()
			c := shippedConfiguration()
			c.Diagnose.ProxyLimit = new(1)
			c.Diagnose.DirectLast = allow
			c.Proxies = map[string]string{"z": dead.URL, "a": dead.URL}
			var out bytes.Buffer
			err := diagnoseURL(source.URL, nil, nil, false, false, c, discoveryOutput{writer: &out, json: true})
			var report discoveryReport
			if err == nil || json.Unmarshal(out.Bytes(), &report) != nil || !reflect.DeepEqual(report.UnavailableProxies, []string{"a"}) {
				t.Fatalf("report=%s error=%v", out.String(), err)
			}
			if allow {
				if hits.Load() < 2 || len(report.Attempts) != 3 || report.Attempts[0].Method != "plain" || report.Attempts[0].Route != "direct" || report.StopReason != "no_match" {
					t.Fatalf("direct hits=%d report=%s", hits.Load(), out.String())
				}
			} else if hits.Load() != 0 || len(report.Attempts) != 0 || report.StopReason != "proxy_unavailable" {
				t.Fatalf("unexpected fallback: hits=%d report=%s", hits.Load(), out.String())
			}
		})
	}
}

// Hold the greeting response until the test releases the proxy.
func greetingServer(t *testing.T, arrived chan<- struct{}, release <-chan struct{}, reply byte) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		var buf [3]byte
		if _, err := io.ReadFull(conn, buf[:]); err != nil || buf != [3]byte{5, 1, 0} {
			return
		}
		arrived <- struct{}{}
		<-release
		_, _ = conn.Write([]byte{5, reply})
	}()
	return "socks5://" + listener.Addr().String()
}

func TestProbeConcurrentSelection(t *testing.T) {
	arrived := make(chan struct{}, 3)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	c := proxyConfig{Proxies: map[string]string{
		"c": greetingServer(t, arrived, release, 0),
		"b": greetingServer(t, arrived, release, 0),
		"a": greetingServer(t, arrived, release, 255),
	}}
	routes, err := c.routes()
	if err != nil {
		t.Fatal(err)
	}
	run := diagnosticRun{routes: routes, discoveryPolicy: diagnoseConfiguration{ProxyLimit: new(1)}}
	done := make(chan struct{})
	var selected, skipped []string
	go func() {
		defer close(done)
		selected, skipped = run.availableRoutes(t.Context())
	}()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for range 3 {
		select {
		case <-arrived:
		case <-timer.C:
			t.Fatal("missing SOCKS greetings")
		}
	}
	close(release)
	<-done
	if !reflect.DeepEqual(selected, []string{"b"}) || !reflect.DeepEqual(skipped, []string{"a"}) {
		t.Fatalf("selected=%v skipped=%v", selected, skipped)
	}
}

func TestProbeCancellationDoesNotFallBack(t *testing.T) {
	arrived := make(chan struct{}, 1)
	release := make(chan struct{})
	defer close(release)
	endpoint := greetingServer(t, arrived, release, 0)
	routes, err := (proxyConfig{Proxies: map[string]string{"one": endpoint}}).routes()
	if err != nil {
		t.Fatal(err)
	}
	run := diagnosticRun{routes: routes, budget: time.Minute, discoveryPolicy: diagnoseConfiguration{ProxyLimit: new(1), DirectLast: true}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan discoveryReport, 1)
	go func() { result <- run.discover(ctx, "http://127.0.0.1:1/", nil, requestDefaults{}) }()
	select {
	case <-arrived:
		cancel()
	case <-time.After(2 * time.Second):
		t.Fatal("missing SOCKS greeting")
	}
	report := <-result
	if report.StopReason != "cancelled" || len(report.Attempts) != 0 || len(report.UnavailableProxies) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestUnavailableProxyText(t *testing.T) {
	var out bytes.Buffer
	err := writeDiscoveryReport(&out, discoveryReport{UnavailableProxies: []string{"a", "b"}, StopReason: "proxy_unavailable"}, false)
	if err != nil || !strings.Contains(out.String(), "Unavailable proxies: a, b") || strings.Contains(out.String(), "1. ") {
		t.Fatalf("output=%s error=%v", out.String(), err)
	}
}
