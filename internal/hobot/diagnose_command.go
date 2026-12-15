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
	"syscall"
)

func diagnoseCommand(args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("discover", flag.ContinueOnError)
	flags.SetOutput(stderr)
	c := shippedConfiguration()
	options := addConfigurationFlags(flags)
	discoverURL := flags.String("url", "", "compatibility form of the positional discovery URL; do not combine forms")
	checks := addDiscoveryContentFlags(flags)

	autoExit := flags.Bool("auto-exit", false, "exit the interactive report when discovery completes")
	verbose := flags.Bool("v", false, "show discovery attempt progress")
	veryVerbose := flags.Bool("vv", false, "show full safe details and replay commands")
	jsonOutput := flags.Bool("json", false, "machine-readable report without bodies, cookies or URL query")
	solver := flags.String("flare-solverr", "", "FlareSolverr endpoint; overrides diagnose.solvers (loopback control fixture with --control-fixture)")
	control := flags.Bool("control-fixture", false, "confirm a local loopback control fixture for the solver-owned reference")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: hobot discover <url> [options]\nOptions may precede or follow the URL; --url <url> remains supported\nTry every method: plain → tls_fingerprint → each configured solver → browser\nSuccess requires matching nonempty 2xx content without a challenge\nRefusals and successes continue; budget, cancellation and unsafe methods stop discovery\nSettings: user configuration directory, hobot/diagnose.json\nDirect only without diagnose.proxy_limit; with a limit, direct after proxies requires direct_last=true\nRequires Chromium and a display or xvfb-run on Linux\nFor authorized read-only sources; browser page-initiated POST is allowed and page actions can repeat\nText: interactive tree; click / Enter expand; wheel / arrows scroll; d toggles details; Ctrl+C stops\nCompleted report: q / Esc exit; --auto-exit skips the wait\nMatching HTTP 200 variants print local hobot fetch --replay commands (7-day lifetime)\nRedirected default: concise result; -v attempts; -vv full safe details and serve commands\n--json keeps the complete report at every verbosity level\nReports hide bodies, cookies and URL query; redacted URLs have no replay command")
		flags.PrintDefaults()
	}
	args, err := discoveryArguments(flags, args)
	if err != nil {
		return err
	}
	if err := parseConfiguration(flags, args, &c, options); err != nil {
		return err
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
		if !*control {
			solvers = c.Diagnose.Solvers
		}
		flags.Visit(func(f *flag.Flag) {
			if f.Name == "flare-solverr" {
				if *solver == "" {
					solvers = nil
				} else {
					solvers = []diagnosticSolver{{URL: *solver}}
				}
			}
		})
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
		return diagnoseURL(*discoverURL, *checks, solvers, *control, c, out, *jsonOutput, level, *autoExit)
	}
	return nil
}

func diagnoseURL(rawURL string, checks discoveryContentChecks, solvers []diagnosticSolver, control bool, c configuration, out io.Writer, asJSON bool, level int, autoExit ...bool) error {
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	signalContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	ctx, cancel := context.WithCancel(signalContext)
	defer cancel()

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
	run := diagnosticRun{routes: routes, discoveryPolicy: c.Diagnose, solver: solverRef, solvers: passSolvers, solverPass: len(passSolvers) > 0, fingerprints: fingerprints, budget: c.Diagnose.Budget.Duration}
	var tree *discoveryTree
	var terminal *discoveryTerminal
	if !asJSON && level == 0 {
		tree, err = startDiscoveryTree(out, cancel)
		if err != nil {
			return fmt.Errorf("start discovery terminal: %w", err)
		}
	}
	if tree != nil {
		run.observer = tree
		defer tree.view.Close()
	} else {
		terminal = newDiscoveryTerminal(out, rawURL, asJSON, level)
		if terminal != nil {
			run.observer = terminal
		}
	}
	report := run.discover(ctx, rawURL, checks, c.RequestDefaults)
	if c.Diagnose.ProxyLimit != nil {
		report.proxyCount = len(diagnosticCandidates(routes))
	}
	if tree != nil {
		if err := tree.finish(out, report, len(autoExit) > 0 && autoExit[0], ctx); err != nil {
			return err
		}
	} else if terminal != nil {
		if err := terminal.finish(report); err != nil {
			return err
		}
	} else if asJSON || level >= 2 {
		if err := writeDiscoveryReport(out, report, asJSON); err != nil {
			return err
		}
	} else if err := writeDiscoverySummary(out, report); err != nil {
		return err
	}
	if report.StopReason != "" {
		return errors.New("automatic discovery finished without a result; see report")
	}
	return nil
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
