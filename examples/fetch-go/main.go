// Send one trusted Operation from stdin to the running Hobot service.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	err := fetch(ctx, "http://127.0.0.1:3030/fetch", os.Stdin, os.Stdout)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func fetch(ctx context.Context, endpoint string, in io.Reader, out io.Writer) error {
	operation, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	var op struct {
		Mode    string
		Request struct{ URL string }
	}
	if json.Unmarshal(operation, &op) != nil || op.Mode == "" || op.Request.URL == "" {
		return fmt.Errorf("expected one fetch Operation with mode and request.url")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(operation))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("service HTTP %d", resp.StatusCode)
	}
	envelope, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	var result struct{ Status int }
	if json.Unmarshal(envelope, &result) != nil || result.Status == 0 {
		return fmt.Errorf("invalid Hobot response")
	}
	if result.Status < 200 || result.Status >= 300 {
		return fmt.Errorf("upstream HTTP %d", result.Status)
	}
	_, err = out.Write(envelope)
	return err
}
