# configuration Specification

## Purpose

Defines Hobot’s single source of configurable defaults, partial administrative overrides, and explicit operation requirements without changing transport limits or failure handling.

## Requirements

### Requirement: Single source of defaults
The service SHALL read configurable defaults from the shipped `defaults.json` embedded in the binary. For serve and fetch, a partial `--config` SHALL override only the values it specifies, and explicit flags SHALL take final precedence. Zero and false values SHALL be preserved.

#### Scenario: Partial file and flag
- **WHEN** the file changes `host_concurrency` and a flag changes it again
- **THEN** the flag takes precedence and all other values retain their defaults

### Requirement: Shared operation timeouts
The service SHALL apply `request_defaults` in serve and discover before validating an operation. An omitted, null, or zero `timeout_ms` SHALL select the effective default. An omitted or null `idle_timeout_ms` SHALL select the effective plain default; an explicit zero SHALL disable the timer. Browser operations SHALL NOT inherit the plain idle timeout, while an explicitly positive idle timeout SHALL remain invalid.

#### Scenario: Explicitly disable idle timeout
- **WHEN** the administrator sets a positive idle timeout and an operation supplies `idle_timeout_ms=0`
- **THEN** the timer is disabled and the operation retains zero

### Requirement: Bounds and compatibility
The serve command SHALL preserve `--proxy-config` support without `--config`, shipped numeric defaults, and Compose overrides. Discover SHALL try every eligible method within the configured budget and reject incompatible settings before requests. CLI fetch SHALL remain a direct GET with a separate timeout. `--print-config` SHALL NOT expose proxy or solver endpoints.

#### Scenario: Preview without network requests
- **WHEN** the command receives `--print-config`
- **THEN** effective settings are printed with endpoints masked, without starting the service or making a request

### Requirement: Browser binary output limit
The shipped serve.browser_base64_limit SHALL be 104857600 bytes. A partial config and explicit --browser-base64-limit SHALL override it using existing precedence. Nonpositive, invalid and MaxInt64-or-larger values SHALL fail configuration validation. Plain and legacy DOM limits SHALL remain unchanged.

#### Scenario: Explicit administrative override
- **WHEN** a config sets browser_base64_limit=8192 and the CLI sets --browser-base64-limit=16384
- **THEN** browser base64 uses 16384, including proxy routes, without changing ordinary browser results

#### Scenario: Chromium buffering and capacity
- **WHEN** a browser base64 operation runs
- **THEN** Network domain buffers use the effective limit and twice that total where representable, but documentation distinguishes these buffers and post-capture size validation from a hard memory or network-read ceiling

#### Scenario: Large success and small limit
- **WHEN** a source exceeds the old 4 MiB DOM ceiling but fits the configured binary limit
- **THEN** browser base64 can return it intact while a smaller configured limit rejects it without partial output

### Requirement: Unambiguous configuration documents
Configuration validation SHALL recursively reject null values and duplicate object fields, including objects inside arrays. Struct field names SHALL compare case-insensitively as in Go JSON decoding. Proxy and pool dictionary names SHALL compare case-sensitively, with exact duplicate names rejected. Errors SHALL NOT disclose values. The same rules SHALL apply to legacy proxy files.

#### Scenario: Solver object in an array
- **WHEN** a solver array element repeats name or URL, or contains null
- **THEN** configuration loading fails before network activity

#### Scenario: Distinct dictionary aliases
- **WHEN** proxies contains East and east with distinct endpoints
- **THEN** both names remain distinct, while repeated East or SERVE and serve are rejected

### Requirement: Single application of explicit flags
The CLI SHALL resolve bundled defaults, file overrides and supported environment overrides before applying explicit flags exactly once. Repeated conditions SHALL preserve their original order and per-flag numbering.

#### Scenario: Repeated content conditions
- **WHEN** discover receives matches, contains and another matches condition
- **THEN** exactly three conditions exist, in command-line order, numbered once per flag

#### Scenario: Override precedence
- **WHEN** a bundled, file, environment and explicit CLI value all specify a serve setting
- **THEN** the CLI value wins, followed by environment, file and bundled defaults

### Requirement: Successful help requests
Run SHALL return success for -h and --help on serve, fetch and discover without starting work. Unknown flags SHALL remain errors.

#### Scenario: Serve help
- **WHEN** serve receives --help
- **THEN** usage is printed and the process exits with status zero

### Requirement: Owned solver dependencies
Hobot SHALL provide distinct managed FlareSolverr and Byparr endpoints using pinned Docker images and dynamically allocated loopback ports. It SHALL verify ownership and image before reuse, report failures without substitution, and preserve external endpoints and disabling. Managed dependencies SHALL support explicit preparation, status and stopping.

#### Scenario: Independent installation
- **WHEN** unrelated applications occupy ports 8191 and 8192
- **THEN** managed solvers use independently allocated loopback ports and leave unrelated services unchanged

#### Scenario: Disabled dependency
- **WHEN** discovery has an empty solver list or serve has an empty solver endpoint
- **THEN** that command does not start a managed dependency

#### Scenario: Remote daemon
- **WHEN** the selected Docker daemon uses TCP or SSH
- **THEN** managed startup refuses before resolving a loopback endpoint and requires explicit external solver configuration

#### Scenario: Missing runtime
- **WHEN** Docker is unavailable
- **THEN** solver preparation reports an infrastructure failure without substituting a solver, while ordinary plain and browser methods remain available within their existing deadlines

#### Scenario: Discovery inside Compose
- **WHEN** discovery runs inside the supplied Compose service
- **THEN** it uses the two owned sidecar endpoints through its read-only user configuration without requiring a Docker CLI or daemon socket inside the container

### Requirement: Dependency startup preserves ordinary service availability
Discovery SHALL prepare configured managed dependencies within its total budget before fetching. Native serve SHALL listen without waiting for Docker and prepare a selected managed dependency only when a request uses that solver, within the caller deadline.

#### Scenario: Ordinary service without ready Docker
- **WHEN** native serve starts and Docker is missing, slow or has no solver images
- **THEN** ordinary requests are served without starting Docker preparation

#### Scenario: First managed solver use
- **WHEN** an operation needs its configured managed solver
- **THEN** Hobot prepares that dependency automatically within the operation deadline

### Requirement: Run CLI operations inside the API container
The Compose launcher SHALL execute discovery and fetch in the running Hobot API container using the same installed binary. The API, discovery and fetch SHALL load the same read-only profile by default. The launcher SHALL preserve arguments, streams, interactive terminal support and exit status, without starting native Chromium or mounting a Docker socket

#### Scenario: Discovery in the background
- **WHEN** an operator requests headed discovery without a host display
- **THEN** Chromium runs on a private Xvfb display inside the service container

#### Scenario: Share interactive reports
- **WHEN** a writable report directory is configured and mounted at the same path on the host and in the container
- **THEN** interactive discovery replaces report.json there and displays a path usable from the host

#### Scenario: Service not running
- **WHEN** the service container is absent
- **THEN** the launcher returns an error without falling back to host execution

### Requirement: Private FlareSolverr request bodies
The supplied Compose service and native managed FlareSolverr SHALL exclude INFO and DEBUG request body logs while retaining warnings and errors. Native management SHALL refuse to use an existing container with unsafe logging settings without deleting it. External endpoints SHALL remain under operator control.

#### Scenario: New service
- **WHEN** either launcher creates FlareSolverr
- **THEN** a synthetic proxy password in an incoming request does not appear in the informational Docker log

#### Scenario: Existing service
- **WHEN** a managed FlareSolverr has no explicit safe logging level
- **THEN** startup reports a configuration error before sending requests and status and stop remain available
