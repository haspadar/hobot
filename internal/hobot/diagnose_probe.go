package hobot

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/url"
	"sync"
	"time"
)

const (
	probeWorkers = 16
	probeTimeout = 750 * time.Millisecond
)

// Probe only the configured proxy. Never request a destination or send credentials.
func probeEndpoint(parent context.Context, endpoint *url.URL) bool {
	ctx, cancel := context.WithTimeout(parent, probeTimeout)
	defer cancel()
	port := endpoint.Port()
	if port == "" {
		switch endpoint.Scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		default:
			port = "1080"
		}
	}
	address := net.JoinHostPort(endpoint.Hostname(), port)
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	switch endpoint.Scheme {
	case "http":
		return true
	case "https":
		client := tls.Client(conn, &tls.Config{ServerName: endpoint.Hostname(), MinVersion: tls.VersionTLS12})
		return client.HandshakeContext(ctx) == nil
	default:
		return probeSOCKS(ctx, conn, endpoint.User != nil)
	}
}

func probeSOCKS(ctx context.Context, conn net.Conn, auth bool) bool {
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	greeting := []byte{5, 1, 0}
	if auth {
		greeting = []byte{5, 2, 0, 2}
	}
	if _, err := conn.Write(greeting); err != nil {
		return false
	}
	var reply [2]byte
	_, err := io.ReadFull(conn, reply[:])
	return err == nil && reply[0] == 5 && (reply[1] == 0 || auth && reply[1] == 2)
}

// Each worker owns a distinct result slot. Read results only after all workers exit.
func probeCandidates(ctx context.Context, names []string, endpoints map[string]*url.URL) []bool {
	ready := make([]bool, len(names))
	var workers sync.WaitGroup
	width := min(probeWorkers, len(names))
	for start := range width {
		workers.Go(func() {
			for i := start; i < len(names) && ctx.Err() == nil; i += width {
				ready[i] = probeEndpoint(ctx, endpoints[names[i]])
			}
		})
	}
	workers.Wait()
	return ready
}
