package hobot

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"
)

// Run through the same bounded diagnostic transports, rather than flattening a
// successful browser, fingerprint or proxy operation into fetch's ordinary GET.
func fetchDiscoveryReplay(id string, out io.Writer) error {
	record, err := readDiscoveryReplay(id)
	if err != nil {
		return err
	}
	operation := record.Operation
	config, err := loadDiscoveryConfiguration()
	if err != nil {
		return err
	}
	routes, err := config.proxyConfig().routes()
	if err != nil {
		return errors.New("invalid diagnostic proxy configuration")
	}
	if operation.Proxy != "" && routes.endpoints[operation.Proxy] == nil {
		return errors.New("saved proxy is not configured; restore diagnostic configuration or run discover again")
	}
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	run := diagnosticRun{routes: routes, fingerprints: fingerprints}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, operation.timeout())
	defer cancel()
	transport := "plain"
	solver := ""
	switch {
	case operation.Mode == "browser":
		transport = "browser"
		// Reuse the saved headers; do not spend this operation's timeout on
		// another capture navigation. A headless Linux session still needs Xvfb.
		if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			env, closeDisplay, err := virtualDisplay(ctx)
			if err != nil {
				return errors.New("replay browser unavailable; check Chromium and display")
			}
			defer closeDisplay()
			run.display = env
		}
		run.browser = diagnosticChromium("", true, run.display...)
		defer run.browser.Close()
	case operation.Request.Cloudflare:
		transport = "cloudflare"
		solver, err = replaySolver(record, config)
		if err != nil {
			return err
		}
	}
	trace := &diagnosticTrace{phase: "setup", allowPagePOST: transport == "browser"}
	work := context.WithValue(ctx, diagnosticKey{}, trace)
	result, err := run.fetch(work, diagnosticCase{Transport: transport, Operation: operation, solverURL: solver}, trace)
	if trace.browserCleanup != nil {
		trace.browserCleanup()
	}
	if err != nil {
		return errors.New("replay fetch failed; run discover again to diagnose")
	}
	body := []byte(result.Body)
	if result.BodyEncoding == "base64" {
		body, err = base64.StdEncoding.DecodeString(result.Body)
		if err != nil {
			return errors.New("invalid replay response encoding")
		}
	}
	_, err = out.Write(body)
	return err
}

func loadDiscoveryConfiguration() (configuration, error) {
	config := shippedConfiguration()
	flags := flag.NewFlagSet("discover", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	options := addConfigurationFlags(flags)
	err := parseConfiguration(flags, nil, &config, options)
	return config, err
}
