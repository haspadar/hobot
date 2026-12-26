package hobot

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

//go:embed defaults.json
var bundledConfiguration []byte

// Shipped values are read-only; each command decodes its own independent copy.
func shippedConfiguration() configuration {
	var c configuration
	if err := json.Unmarshal(bundledConfiguration, &c); err != nil {
		panic("invalid bundled defaults.json")
	}
	return c
}

type configDuration struct{ time.Duration }

func (d *configDuration) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return errors.New("duration must be a string")
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return errors.New("invalid duration")
	}
	d.Duration = value
	return nil
}
func (d configDuration) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

type configuration struct {
	Serve           serveConfiguration    `json:"serve"`
	RequestDefaults requestDefaults       `json:"request_defaults"`
	Diagnose        diagnoseConfiguration `json:"diagnose"`
	Fetch           fetchConfiguration    `json:"fetch"`
	Proxies         map[string]string     `json:"proxies"`
	Pools           map[string][]string   `json:"pools"`
}
type serveConfiguration struct {
	ForbiddenRetries     int            `json:"forbidden_retries"`
	Addr                 string         `json:"addr"`
	AllowWildcard        bool           `json:"allow_wildcard"`
	Headed               bool           `json:"headed"`
	BrowserConcurrency   int            `json:"browser_concurrency"`
	MaxConcurrency       int            `json:"max_concurrency"`
	HostConcurrency      int            `json:"host_concurrency"`
	HostFailureThreshold int            `json:"host_failure_threshold"`
	HostFailureCooldown  configDuration `json:"host_failure_cooldown"`
	BrowserBase64Limit   int            `json:"browser_base64_limit"`
	PlainBase64Limit     int            `json:"plain_base64_limit"`
	FlareSolverr         string         `json:"flare_solverr"`
	SolverTimeout        configDuration `json:"flare_solverr_timeout"`
	SolverAttempts       int            `json:"flare_solverr_attempts"`
	SolverBackoff        configDuration `json:"flare_solverr_backoff"`
}
type requestDefaults struct {
	TimeoutMS     int `json:"timeout_ms"`
	IdleTimeoutMS int `json:"idle_timeout_ms"`
}

const maxDiagnosticProxies = 256

type diagnoseConfiguration struct {
	SolverAttempts int                `json:"solver_attempts"`
	Budget         configDuration     `json:"budget"`
	ProxyConfig    string             `json:"proxy_config,omitempty"`
	ProxyLimit     *int               `json:"proxy_limit,omitempty"`
	DirectLast     bool               `json:"direct_last,omitempty"`
	Solvers        []diagnosticSolver `json:"solvers,omitempty"`
}

// diagnosticSolver names one FlareSolverr-compatible endpoint. The list order
// in diagnose.solvers is the order discovery tries them.
type diagnosticSolver struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}
type fetchConfiguration struct {
	TimeoutMS int `json:"timeout_ms"`
}

func loadConfiguration(path string) (configuration, error) {
	c := shippedConfiguration()
	if path == "" {
		return c, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return c, errors.New("cannot open config")
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxInput+1))
	if err != nil || len(data) > maxInput {
		return c, errors.New("config must be at most 1 MiB")
	}
	if err := checkConfigObject(data); err != nil {
		return c, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return c, errors.New("invalid config fields or types")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return c, errors.New("config must contain one JSON object")
	}
	return c, nil
}

func (c configuration) proxyConfig() proxyConfig {
	return proxyConfig{discovery: &c.Diagnose, BrowserConcurrency: &c.Serve.BrowserConcurrency, MaxConcurrency: c.Serve.MaxConcurrency, Proxies: c.Proxies, Pools: c.Pools, requestDefaults: &c.RequestDefaults, browserBase64Limit: c.Serve.BrowserBase64Limit, forbiddenRetries: &c.Serve.ForbiddenRetries}
}
func (c configuration) validate() error {
	seenSolvers := make(map[string]bool)
	for _, entry := range c.Diagnose.Solvers {
		if !validSolverName(entry.Name) || seenSolvers[entry.Name] || !validURL(entry.URL) || sensitiveDiagnosticURL(entry.URL) {
			return errors.New("solvers require unique aliases and safe http(s) endpoints")
		}
		seenSolvers[entry.Name] = true
	}

	s := c.Serve
	if s.ForbiddenRetries < 0 || s.ForbiddenRetries > 9 {
		return errors.New("forbidden-retries must be 0..9")
	}
	if s.HostConcurrency < 1 {
		return errors.New("host-concurrency must be a positive integer")
	}
	if s.HostFailureThreshold < 1 || s.HostFailureThreshold > 100 {
		return errors.New("host-failure-threshold must be 1..100")
	}
	if s.HostFailureCooldown.Duration < time.Millisecond || s.HostFailureCooldown.Duration > 30*time.Minute {
		return errors.New("host-failure-cooldown must be 1ms..30m")
	}
	if s.BrowserBase64Limit < 1 || int64(s.BrowserBase64Limit) == int64(^uint64(0)>>1) {
		return errors.New("browser-base64-limit must be a positive integer below MaxInt64")
	}
	if s.PlainBase64Limit < 1 || int64(s.PlainBase64Limit) == int64(^uint64(0)>>1) {
		return errors.New("plain-base64-limit must be a positive integer below MaxInt64")
	}
	if s.SolverAttempts < 1 || s.SolverAttempts > 10 {
		return errors.New("flare-solverr-attempts must be 1..10")
	}
	if s.SolverTimeout.Duration < time.Millisecond {
		return errors.New("flare-solverr-timeout must be at least 1ms")
	}
	if s.SolverBackoff.Duration < 0 {
		return errors.New("flare-solverr-backoff must not be negative")
	}
	if c.RequestDefaults.TimeoutMS < 1 || c.RequestDefaults.TimeoutMS > 300000 || c.RequestDefaults.IdleTimeoutMS < 0 || c.RequestDefaults.IdleTimeoutMS > 300000 {
		return errors.New("request_defaults requires timeout_ms 1..300000 and idle_timeout_ms 0..300000")
	}
	if c.Fetch.TimeoutMS < 1 || c.Fetch.TimeoutMS > 300000 {
		return errors.New("fetch timeout_ms must be 1..300000")
	}
	if c.Diagnose.Budget.Duration < time.Millisecond || c.Diagnose.Budget.Duration > 30*time.Minute {
		return errors.New("diagnose budget must be 1ms..30m")
	}
	if c.Diagnose.SolverAttempts < 1 || c.Diagnose.SolverAttempts > 3 {
		return errors.New("diagnose solver_attempts must be 1..3")
	}
	if limit := c.Diagnose.ProxyLimit; limit != nil && (*limit < 0 || *limit > maxDiagnosticProxies) {
		return errors.New("diagnose proxy_limit must be 0..256")
	}
	if c.Diagnose.DirectLast && c.Diagnose.ProxyLimit == nil {
		return errors.New("diagnose direct_last requires explicit proxy_limit")
	}
	_, err := c.proxyConfig().routes()
	return err
}

func addRequestFlags(flags *flag.FlagSet, c *configuration) {
	flags.IntVar(&c.RequestDefaults.TimeoutMS, "timeout-ms", c.RequestDefaults.TimeoutMS, "default total operation timeout, ms")
	flags.IntVar(&c.RequestDefaults.IdleTimeoutMS, "idle-timeout-ms", c.RequestDefaults.IdleTimeoutMS, "default plain idle timeout, ms (0 disables it)")
}

type configurationFlags struct {
	path, legacy string
	print        bool
}

func addConfigurationFlags(flags *flag.FlagSet) *configurationFlags {
	options := &configurationFlags{}
	if flags.Name() != "discover" {
		flags.StringVar(&options.path, "config", "", "partial JSON override of the default configuration")
	}
	if flags.Name() == "serve" {
		flags.StringVar(&options.legacy, "proxy-config", "", "legacy proxy JSON; incompatible with --config")
	}
	flags.BoolVar(&options.print, "print-config", false, "print effective configuration without endpoints and exit")
	return options
}
func parseConfiguration(flags *flag.FlagSet, args []string, c *configuration, options *configurationFlags) error {
	if err := selectConfiguration(flags, args, options); err != nil {
		return err
	}
	if options.path != "" && options.legacy != "" {
		return errors.New("use --config or --proxy-config, not both")
	}
	path := options.path
	if flags.Name() == "discover" {
		dir, dirErr := os.UserConfigDir()
		if dirErr != nil || !filepath.IsAbs(dir) {
			return errors.New("cannot locate diagnose user config directory")
		}
		path = filepath.Join(dir, "hobot", "diagnose.json")
		if _, statErr := os.Lstat(path); errors.Is(statErr, os.ErrNotExist) {
			path = ""
		} else if statErr != nil {
			return errors.New("cannot access diagnose user config")
		}
	}
	loaded, err := loadConfiguration(path)
	if err != nil {
		return err
	}
	if options.legacy != "" {
		legacy, err := loadProxyConfig(options.legacy)
		if err != nil {
			return err
		}
		loaded.Proxies, loaded.Pools = legacy.Proxies, legacy.Pools
		loaded.Serve.MaxConcurrency = legacy.MaxConcurrency
		if legacy.BrowserConcurrency != nil {
			loaded.Serve.BrowserConcurrency = *legacy.BrowserConcurrency
		}
	}
	if flags.Name() == "discover" && loaded.Diagnose.ProxyConfig != "" {
		if !filepath.IsAbs(loaded.Diagnose.ProxyConfig) {
			return errors.New("diagnose proxy_config must be an absolute path")
		}
		if len(loaded.Proxies) != 0 || len(loaded.Pools) != 0 {
			return errors.New("diagnose proxy_config conflicts with inline proxies or pools")
		}
		proxy, proxyErr := loadProxyConfig(loaded.Diagnose.ProxyConfig)
		if proxyErr != nil {
			return errors.New("cannot load diagnose proxy_config")
		}
		loaded.Proxies, loaded.Pools = proxy.Proxies, proxy.Pools
	}
	if flags.Name() == "serve" {
		for name, target := range map[string]*int{"HOBOT_HOST_CONCURRENCY": &loaded.Serve.HostConcurrency, "HOBOT_PLAIN_BASE64_LIMIT": &loaded.Serve.PlainBase64Limit} {
			if raw := os.Getenv(name); raw != "" {
				value, err := strconv.Atoi(raw)
				if err != nil {
					return fmt.Errorf("%s must be an integer", name)
				}
				*target = value
			}
		}
	}
	*c = loaded
	if err := flags.Parse(args); err != nil {
		return err
	}
	return c.validate()
}
func printConfiguration(out io.Writer, c configuration) error {
	// Endpoints may contain credentials, query tokens or secrets in paths.
	if c.Serve.FlareSolverr != "" {
		c.Serve.FlareSolverr = "[configured]"
	}
	if len(c.Diagnose.Solvers) > 0 {
		solvers := append([]diagnosticSolver(nil), c.Diagnose.Solvers...)
		for i := range solvers {
			if solvers[i].URL != "" {
				solvers[i].URL = "[configured]"
			}
		}
		c.Diagnose.Solvers = solvers
	}
	redacted := make(map[string]string, len(c.Proxies))
	for name := range c.Proxies {
		redacted[name] = "[configured]"
	}
	c.Proxies = redacted
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(c)
}
func (d requestDefaults) apply(o *Operation) {
	if o.TimeoutMS == 0 {
		o.TimeoutMS = d.TimeoutMS
	}
	if (o.Mode == "" || o.Mode == "plain") && !o.idleTimeoutSet && o.IdleTimeoutMS == 0 {
		o.IdleTimeoutMS = d.IdleTimeoutMS
	}
}

func addServeFlags(flags *flag.FlagSet, c *configuration) {
	s := &c.Serve
	flags.StringVar(&s.Addr, "addr", s.Addr, "HTTP service address")
	flags.BoolVar(&s.AllowWildcard, "allow-wildcard", s.AllowWildcard, "allow binding to all interfaces")
	flags.BoolVar(&s.Headed, "headed", s.Headed, "show Chromium window for local debugging")
	flags.IntVar(&s.BrowserConcurrency, "browser-concurrency", s.BrowserConcurrency, "maximum concurrent Chromium tasks")
	flags.IntVar(&s.MaxConcurrency, "max-concurrency", s.MaxConcurrency, "maximum concurrent operations (0 means no global limit)")
	flags.IntVar(&s.HostConcurrency, "host-concurrency", s.HostConcurrency, "maximum concurrent operations per source host")
	flags.IntVar(&s.HostFailureThreshold, "host-failure-threshold", s.HostFailureThreshold, "final transient failure threshold per host and exit (1..100)")
	flags.DurationVar(&s.HostFailureCooldown.Duration, "host-failure-cooldown", s.HostFailureCooldown.Duration, "circuit cooldown and failure series expiry window (1ms..30m)")
	flags.IntVar(&s.BrowserBase64Limit, "browser-base64-limit", s.BrowserBase64Limit, "maximum raw response bytes for browser/base64")
	flags.IntVar(&s.PlainBase64Limit, "plain-base64-limit", s.PlainBase64Limit, "maximum raw bytes of the final plain/base64 response")
	flags.StringVar(&s.FlareSolverr, "flare-solverr", s.FlareSolverr, "Cloudflare solver address (empty disables it)")
	flags.DurationVar(&s.SolverTimeout.Duration, "flare-solverr-timeout", s.SolverTimeout.Duration, "time allowed per solver attempt")
	flags.IntVar(&s.SolverAttempts, "flare-solverr-attempts", s.SolverAttempts, "number of consecutive solver attempts")
	flags.DurationVar(&s.SolverBackoff.Duration, "flare-solverr-backoff", s.SolverBackoff.Duration, "delay between solver attempts")
	addRequestFlags(flags, c)
}

func configurationError(command string) error {
	return fmt.Errorf("unexpected arguments for command %s", command)
}

func (s serveConfiguration) hostCircuit() hostCircuitConfig {
	return hostCircuitConfig{threshold: s.HostFailureThreshold, cooldown: s.HostFailureCooldown.Duration}
}
