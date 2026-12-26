package hobot

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
)

func diagnoseCommand(args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("discover", flag.ContinueOnError)
	flags.SetOutput(stderr)
	c := shippedConfiguration()
	options := addConfigurationFlags(flags)
	discoverURL := flags.String("url", "", "compatibility form of the positional discovery URL; do not combine forms")
	checks := addDiscoveryContentFlags(flags)

	transport := flags.String("transport", "all", "discovery transport family: all or http (plain HTTP with captured headers)")
	flags.Func("proxy-limit", "responsive distinct proxies: 0 selects all, 1..256 limits this run", func(raw string) error {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 0 || limit > maxDiagnosticProxies {
			return errors.New("proxy-limit must be 0..256")
		}
		c.Diagnose.ProxyLimit = &limit
		return nil
	})
	headed := flags.Bool("headed", false, "only use headed Chromium, including header capture")
	flags.Bool("auto-exit", false, "retained for compatibility, discovery exits automatically")
	verbose := flags.Bool("v", false, "show discovery attempt progress")
	veryVerbose := flags.Bool("vv", false, "show full safe details and service curl commands")
	jsonOutput := flags.Bool("json", false, "machine-readable report without bodies, cookies or URL query")
	solver := flags.String("flare-solverr", "", "FlareSolverr endpoint; overrides diagnose.solvers (loopback control fixture with --control-fixture)")
	control := flags.Bool("control-fixture", false, "confirm a local loopback control fixture for the solver-owned reference")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: hobot discover <url> [options]\nOptions may precede or follow the URL; --url <url> remains supported\nDefault all; --transport http uses only plain with captured headers and no solver preparation\nTry every method: plain → tls_fingerprint → each solver on HTTP and TLS → Chromium\nSuccess requires matching nonempty 2xx content without a challenge\nRefusals and successes continue; budget, cancellation and unsafe methods stop discovery\nSettings: user configuration directory, hobot/diagnose.json\nDirect only without diagnose.proxy_limit; 0 selects all responsive distinct proxies, 1..256 limits them; direct after proxies requires direct_last=true\nDocker tries headless and headed on private Xvfb; --headed selects only headed Chromium\nFor authorized read-only sources; browser page-initiated POST is allowed and page actions can repeat\nRows: HTTP / TLS profile / Solver / Chromium with separate safe routes\nText: interactive tree; click / Enter expand; wheel / arrows scroll; d toggles details; Ctrl+C stops\nPress s or click Skip to skip the current row. Results and report path remain after exit\nOne API JSON on exit: prefer proxy routes, then the least expensive successful method\nRedirected default: concise result; -v attempts; -vv full safe details and serve commands\n--json keeps the complete report at every verbosity level\nReports hide bodies, cookies and URL query; redacted URLs cannot be copied")
		flags.PrintDefaults()
	}
	args, err := discoveryArguments(flags, args)
	if err != nil {
		return err
	}
	if err := parseConfiguration(flags, args, &c, options); err != nil {
		return err
	}
	if *transport != "all" && *transport != "http" {
		return errors.New("transport must be all or http")
	}
	if err := checks.validate(); err != nil {
		return err
	}
	if len(*checks) > 0 && options.print {
		return errors.New("content conditions require a URL and cannot accompany --print-config")
	}
	if *discoverURL != "" && (!validURL(*discoverURL) || sensitiveDiagnosticURL(*discoverURL)) {
		return errors.New("discovery URL requires an http(s) address without credentials or secret parameters")
	}
	var targetSupplied bool
	flags.Visit(func(f *flag.Flag) { targetSupplied = targetSupplied || f.Name == "url" })
	if targetSupplied && *discoverURL == "" {
		return errors.New("discovery URL must not be empty")
	}
	if options.print {
		return printConfiguration(out, c)
	}
	if flags.NArg() != 0 || *discoverURL == "" {
		return errors.New("specify a URL: hobot discover <url> [options]; help: hobot discover --help")
	}
	if *discoverURL != "" {
		// The configured solver list enables the cloudflare pass only for the
		// real target. An explicit --flare-solverr (even empty) overrides it to
		// a single endpoint; the control fixture always requires an explicit
		// endpoint and ignores the configured list.
		var solvers []diagnosticSolver
		if !*control && *transport != "http" {
			solvers = serviceSolvers(c)
		}
		var overrideErr error
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "flare-solverr" && *transport != "http" {
				if *solver == "" {
					solvers = nil
				} else {
					var entry diagnosticSolver
					entry, overrideErr = discoverySolverOverride(c, *solver)
					solvers = []diagnosticSolver{entry}
				}
			}
		})
		if overrideErr != nil {
			return overrideErr
		}

		for _, s := range solvers {
			if !*control {
				if !validURL(s.URL) || sensitiveDiagnosticURL(s.URL) {
					return errors.New("solver requires an http(s) address without credentials")
				}
			} else if !diagnosticLoopback(s.URL) || sensitiveDiagnosticURL(s.URL) || !diagnosticLoopback(*discoverURL) {
				return errors.New("FlareSolverr control fixture requires loopback source and solver URLs")
			}
		}
		level := 0
		if *verbose {
			level = 1
		}
		if *veryVerbose {
			level = 2
		}
		return diagnoseURLWithTransport(*transport, *discoverURL, *checks, solvers, *control, *headed, c, discoveryOutput{writer: out, json: *jsonOutput, verbosity: level})
	}
	return nil
}

func diagnoseURL(rawURL string, checks discoveryContentChecks, solvers []diagnosticSolver, control, headed bool, c configuration, output discoveryOutput) error {
	return diagnoseURLWithTransport("all", rawURL, checks, solvers, control, headed, c, output)
}

func diagnoseURLWithTransport(transport, rawURL string, checks discoveryContentChecks, solvers []diagnosticSolver, control, headed bool, c configuration, output discoveryOutput) error {
	if transport == "http" {
		solvers = nil
	}
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	signalContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	ctx, cancel := context.WithTimeout(signalContext, c.Diagnose.Budget.Duration)
	defer cancel()

	// Dependency startup consumes the same overall budget as discovery.
	dependencyErrors := make(map[string]error)
	for _, solver := range solvers {
		if _, err := resolveSolverEndpoint(ctx, solver.URL); err != nil {
			dependencyErrors[solver.URL] = err
			if dependency, managed := managedDependency(solver.URL); managed {
				_, _ = fmt.Fprintf(os.Stderr, "Managed %s unavailable: %v\n", dependency.kind, err)
			}
		}
	}
	routes, err := c.proxyConfig().routes()
	if err != nil {
		return errors.New("invalid proxy-config")
	}
	solverRef := ""
	var passSolvers []diagnosticSolver
	if control {
		if len(solvers) > 0 {
			solverRef = solvers[0].URL
		}
	} else {
		passSolvers = solvers
	}
	run := diagnosticRun{httpOnly: transport == "http", dependencyErrors: dependencyErrors, headed: headed, bothBrowsers: !headed && !control && runtime.GOOS == "linux" && os.Getenv("HOBOT_DISCOVER_BOTH") == "1", routes: routes, discoveryPolicy: c.Diagnose, solver: solverRef, solvers: passSolvers, solverPass: len(passSolvers) > 0, fingerprints: fingerprints, budget: c.Diagnose.Budget.Duration}
	presentation, err := output.start(rawURL, cancel)
	if err != nil {
		return err
	}
	defer presentation.close()
	run.observer = presentation.observer
	report := run.discover(ctx, rawURL, checks, c.RequestDefaults)
	if c.Diagnose.ProxyLimit != nil {
		report.proxyCount = len(distinctProxyNames(routes))
	}
	if err := presentation.finish(report, ctx); err != nil {
		return err
	}
	if presentation.tree != nil && report.StopReason != "" {
		return errDiscoveryReported
	}
	return discoveryCompletionError(report)
}

func diagnosticLoopback(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || !validURL(raw) {
		return false
	}
	if u.Hostname() == "localhost" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && ip.IsLoopback()
}
