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
	"os/exec"
	"os/signal"
	"syscall"
)

func diagnoseCommand(args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("diagnose", flag.ContinueOnError)
	flags.SetOutput(stderr)
	c := shippedConfiguration()
	options := addConfigurationFlags(flags)
	planPath := flags.String("plan", "", "JSON with an explicit cases list for one authorized URL")
	discoverURL := flags.String("url", "", "one URL for automatic method discovery (mutually exclusive with --plan)")
	checks := addDiscoveryContentFlags(flags)

	jsonOutput := flags.Bool("json", false, "machine-readable report without bodies, cookies or URL query")
	curlEnabled := flags.Bool("enable-curl", false, "explicitly enable reference curl if installed")
	solver := flags.String("flare-solverr", "", "FlareSolverr endpoint; overrides diagnose.solvers (loopback control fixture with --control-fixture)")
	control := flags.Bool("control-fixture", false, "confirm a local loopback control fixture for the solver-owned reference")
	selected := flags.String("select", "", "successful case name for manual Operation export")
	output := flags.String("output", "", "new Operation file; requires --select")
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: hobot diagnose --plan plan.json | --url <url> [options]\n--plan: compare an explicit list of cases for one URL; HTTP 200 requires an explicit content check\n--url: discover a method (capture Chromium headers → plain → fingerprint → cloudflare pass → browser); the cloudflare pass tries each configured diagnose.solvers entry in order, or a single --flare-solverr, without --control-fixture; direct route only without diagnose.proxy_limit; set the limit in the user configuration (1–256); direct after proxies requires direct_last=true; success requires a nonempty 2xx response without a challenge, checked against all supplied content conditions\nSettings: user configuration directory, hobot/diagnose.json (budget, timeouts and routes)\n--url requires Chromium and a display or xvfb-run on Linux\n--url report: proxy checks, captured headers and live attempts in a terminal; use --json for automation\nFor owned or authorized sources; no diagnostic retries\n--plan: GET/HEAD only; --url: initial GET, page-initiated POST allowed in the browser attempt without address lists, flags or confirmation\n--url attempts can repeat page actions; the caller accepts this risk\n401/403 or challenge: stops the series in --plan; recorded as a refusal in --url and discovery continues\nURL query is hidden in the report; the selected public URL is saved in the scenario\nDo not put secrets in URLs, selectors or ordinary headers; name filtering cannot detect arbitrary secrets")
		flags.PrintDefaults()
	}
	if err := parseConfiguration(flags, args, &c, options); err != nil {
		return err
	}
	if err := checks.validate(); err != nil {
		return err
	}
	if len(*checks) > 0 && (*planPath != "" || options.print) {
		return errors.New("content conditions apply only with --url and cannot accompany --plan or --print-config")
	}
	if options.print {
		return printConfiguration(out, c)
	}
	if flags.NArg() != 0 || (*planPath == "" && *discoverURL == "") {
		return errors.New("specify --plan or --url; help: hobot diagnose --help")
	}
	if *planPath != "" && *discoverURL != "" {
		return errors.New("--plan and --url are mutually exclusive")
	}
	if *discoverURL != "" {
		if !validURL(*discoverURL) || sensitiveDiagnosticURL(*discoverURL) {
			return errors.New("--url requires an http(s) address without credentials or secret parameters")
		}
		if *selected != "" || *output != "" || *curlEnabled {
			return errors.New("--select, --output and --enable-curl apply only with --plan")
		}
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
		return diagnoseURL(*discoverURL, *checks, solvers, *control, c, out, *jsonOutput)
	}
	if len(*checks) > 0 {
		return errors.New("content conditions apply only with --url")
	}
	if (*selected == "") != (*output == "") {
		return errors.New("--select and --output must be specified together")
	}
	file, err := os.Open(*planPath)
	if err != nil {
		return errors.New("could not open plan")
	}
	plan, err := readDiagnosticPlan(file)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	config := c.proxyConfig()
	routes, err := config.routes()
	if err != nil {
		return errors.New("invalid proxy-config")
	}
	cases, err := plan.prepareWithDefaults(routes, c.RequestDefaults)
	if err != nil {
		return err
	}
	if err := diagnosticCapabilities(cases, *curlEnabled, *solver, *control); err != nil {
		return err
	}
	browser := newDiagnosticBrowserFetcher("")
	defer browser.Close()
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	run := diagnosticRun{routes: routes, browser: browser, solver: *solver, budget: c.Diagnose.Budget.Duration, fingerprints: fingerprints}
	report := run.execute(ctx, cases)
	if err := writeDiagnosticReport(out, report, *jsonOutput); err != nil {
		return err
	}
	if err := diagnosticOutcome(report, *selected != ""); err != nil {
		return err
	}
	if *selected != "" {
		return exportDiagnostic(cases, report, *selected, *output)
	}
	return nil
}

func diagnosticOutcome(report diagnosticReport, selecting bool) error {
	if report.StopReason != "" {
		return fmt.Errorf("series stopped: %s; see report", report.StopReason)
	}
	for _, item := range report.Cases {
		if item.ClientStatus != "ok" || (!selecting && item.CheckStatus != "pass") {
			return errors.New("diagnostics contain unsuccessful cases; see report")
		}
	}
	return nil
}

func diagnoseURL(rawURL string, checks discoveryContentChecks, solvers []diagnosticSolver, control bool, c configuration, out io.Writer, asJSON bool) error {
	fingerprints := newFingerprintPool()
	defer fingerprints.close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
	run.terminal = newDiscoveryTerminal(out, rawURL, asJSON)
	report := run.discover(ctx, rawURL, checks, c.RequestDefaults)
	if run.terminal != nil {
		if err := run.terminal.finish(report); err != nil {
			return err
		}
	} else if err := writeDiscoveryReport(out, report, asJSON); err != nil {
		return err
	}
	if report.StopReason != "" {
		return errors.New("automatic discovery finished without a result; see report")
	}
	return nil
}

func diagnosticCapabilities(cases []diagnosticCase, curlEnabled bool, solver string, control bool) error {
	for _, c := range cases {
		if c.Transport == "curl" {
			if !curlEnabled {
				return errors.New("curl requires explicit --enable-curl")
			}
			if _, err := exec.LookPath("curl"); err != nil {
				return errors.New("curl unavailable")
			}
			if c.Operation.IdleTimeoutMS != 0 {
				return errors.New("reference curl does not support idle_timeout_ms")
			}
		}
		if c.Transport == "flaresolverr" && (!control || !diagnosticLoopback(solver) || !diagnosticLoopback(c.Operation.Request.URL)) {
			return errors.New("FlareSolverr requires --control-fixture and loopback source and solver URLs")
		}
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
