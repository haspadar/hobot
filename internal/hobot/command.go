package hobot

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Run executes the Hobot command and returns its process exit status.
func Run(args []string) int {
	if len(args) == 0 {
		return usage()
	}
	var err error
	switch args[0] {
	case "solvers":
		err = solversCommand(args[1:])
	case "discover":
		err = diagnoseCommand(args[1:], os.Stdout, os.Stderr)
	case "serve":
		err = serveCommand(args[1:])
	case "fetch":
		err = fetchCommand(args[1:], os.Stdout)
	default:
		return usage()
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func usage() int {
	fmt.Fprintln(os.Stderr, "Usage: hobot fetch <url>, hobot serve, hobot solvers ensure|status|stop or hobot discover --help")
	return 1
}

func fetchCommand(args []string, out io.Writer) error {
	c := shippedConfiguration()
	flags := flag.NewFlagSet("fetch", flag.ContinueOnError)
	options := addConfigurationFlags(flags)
	delay := flags.Int("delay-before-ms", 0, "delay before GET, ms (0..30000)")
	flags.IntVar(&c.Fetch.TimeoutMS, "timeout-ms", c.Fetch.TimeoutMS, "direct GET timeout, ms")
	if err := parseConfiguration(flags, args, &c, options); err != nil {
		return err
	}
	if options.print {
		return printConfiguration(out, c)
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: hobot fetch [options] <url>")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.Fetch.TimeoutMS)*time.Millisecond)
	defer cancel()
	operation := Operation{DelayBeforeMS: *delay}
	if err := consumePlainDelay(ctx, &operation); err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, flags.Arg(0), nil)
	if err != nil {
		return &publicFetchError{"invalid request URL", err}
	}
	client := http.Client{}
	response, err := client.Do(request)
	if err != nil {
		return safeFetchError(err)
	}
	_, copyErr := io.Copy(out, response.Body)
	return safeFetchError(errors.Join(copyErr, response.Body.Close()))
}

func serveCommand(args []string) error {
	c := shippedConfiguration()
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	options := addConfigurationFlags(flags)
	addServeFlags(flags, &c)
	if err := parseConfiguration(flags, args, &c, options); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return configurationError("serve")
	}
	if options.print {
		return printConfiguration(os.Stdout, c)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if _, managed := managedDependency(c.Serve.FlareSolverr); managed {
		for _, alias := range []string{managedFlareSolverr, managedByparr} {
			if _, err := resolveSolverEndpoint(ctx, alias); err != nil {
				_, _ = fmt.Fprintln(os.Stderr, err)
			}
		}
	}
	s := c.Serve
	solver := solverConfig{baseURL: s.FlareSolverr, timeout: s.SolverTimeout.Duration, attempts: s.SolverAttempts, backoff: s.SolverBackoff.Duration}
	return serve(ctx, s.Addr, solver, s.Headed, s.AllowWildcard, s.HostConcurrency, s.PlainBase64Limit, s.hostCircuit(), c.proxyConfig())
}
