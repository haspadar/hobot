## ADDED Requirements

### Requirement: Select discovery transport families
Discovery SHALL accept `--transport all` and `--transport http`, defaulting to all. HTTP selection SHALL run only plain HTTP candidates after ordinary Chromium header capture, without TLS profile candidates, browser navigation candidates, solver requests or solver dependency preparation. Route eligibility, redirects, content checks, budgets and safe exports SHALL remain enforced. Invalid transport values SHALL fail before requests without echoing supplied values.

#### Scenario: HTTP-only discovery with configured solvers
- **WHEN** an operator selects `--transport http` with configured managed solvers
- **THEN** discovery captures headers and tries plain HTTP on selected routes without resolving, preparing or calling solvers and without running TLS profile or browser navigation candidates

#### Scenario: Default complete discovery
- **WHEN** transport selection is omitted or all
- **THEN** discovery preserves the complete existing ladder and solver preparation

#### Scenario: Invalid selection
- **WHEN** a caller supplies another transport value
- **THEN** discovery fails before requests without exposing that value

## MODIFIED Requirements

### Requirement: Trusted diagnose routes
Discover SHALL load os.UserConfigDir()/hobot/diagnose.json, ignoring cwd configuration. Missing user configuration SHALL preserve existing behavior. Invalid user configuration SHALL fail closed. CLI flags SHALL NOT replace the user file; the supported proxy limit override SHALL affect only the current invocation.

#### Scenario: Configured route discovery
- **WHEN** diagnose.proxy_limit is zero or an integer from 1 through 256
- **THEN** discovery probes distinct endpoints in sorted alias order and selects all responsive endpoints for zero or up to the positive limit, appending direct only when direct_last=true

#### Scenario: Connection failure
- **WHEN** connecting to the selected proxy fails before a source response
- **THEN** discovery may try the next configured route within the shared limits

#### Scenario: Source contacted
- **WHEN** a source responds, including mismatch, HTTP error or challenge
- **THEN** the attempt is recorded and discovery continues with the next route or method within the shared limits, without changing the route of an in-flight request

#### Scenario: Unsupported proxy transport
- **WHEN** a transport cannot honor an explicit proxy
- **THEN** it never sends a direct request

#### Scenario: Shared proxy configuration
- **WHEN** diagnose.proxy_config names an absolute existing legacy proxy file
- **THEN** discover reads it at each startup and rejects conflicts with inline proxies or pools before sending requests

### Requirement: Positive diagnostic proxy limit
An explicitly set diagnose.proxy_limit SHALL be an integer from 0 through 256. Zero SHALL mean all responsive distinct endpoints in sorted alias order. If absent, discovery SHALL remain direct-only with no automatic proxy selection, and --print-config SHALL omit the field. direct_last SHALL require an explicit proxy_limit, including zero.

#### Scenario: Invalid explicit limit
- **WHEN** diagnose.proxy_limit is negative or above 256
- **THEN** the configuration is rejected before any requests

#### Scenario: Omitted proxy limit
- **WHEN** proxy_limit is absent and direct_last is disabled, even if proxies are configured
- **THEN** discovery uses only direct and --print-config omits proxy_limit

#### Scenario: Direct last without limit
- **WHEN** direct_last=true but proxy_limit is not set
- **THEN** the configuration is rejected before any requests

#### Scenario: Unlimited routes
- **WHEN** proxy_limit=0 and direct_last=true
- **THEN** discovery selects every responsive distinct endpoint once and appends direct

### Requirement: keep-diagnostic-proxy-limit-in-config
Configuration diagnose.proxy_limit SHALL control proxy count unless `--proxy-limit` explicitly overrides it for the current run. The flag SHALL accept 0 through 256 without modifying the user file. CLI help SHALL describe zero, the positive range, direct-only discovery when absent and direct_last opt-in when set. The underscore spelling SHALL remain unsupported.

#### Scenario: Consumer contract
- **WHEN** a caller passes --proxy-limit 0 with a configured positive limit
- **THEN** that invocation selects all responsive distinct endpoints and a subsequent invocation without the flag retains the configured limit

#### Scenario: Unsupported spelling
- **WHEN** a caller passes --proxy_limit
- **THEN** discover rejects the unknown flag before starting discovery

### Requirement: Readable discovery method and route columns
Live interactive discovery rows SHALL show aligned method and route columns. Methods SHALL distinguish HTTP, TLS profile, Solver and Chromium. Proxy aliases SHALL identify routes consistently across stages and skipped routes instead of proxy numbers. Expanded details SHALL explain transport and solver role.

#### Scenario: Mixed routes
- **WHEN** discovery tries plain, fingerprint, solver and browser stages
- **THEN** each started and completed row shows its method and configured proxy name
- **AND** expanding a proxy row reveals its full safe alias and expanding a solver row explains its Cloudflare role

#### Scenario: Narrow terminal
- **WHEN** a terminal is resized to 24 columns
- **THEN** status and distinguishable method remain visible, with full route details on expansion
- **AND** wider terminals retain routes, elapsed time and copy hints as space permits

### Requirement: Safe route labels
Interactive discovery SHALL show selected proxy names and count, portable headers and named attempt routes. Long values SHALL use terminal-cell-aware ellipses preserving graphemes, with complete safe text on Enter. Endpoints and credentials SHALL remain hidden. Formatting SHALL preserve request and export semantics, colors and native interaction.

#### Scenario: Inspect preparation
- **WHEN** proxy selection and header capture complete
- **THEN** Selected and the three portable header rows are visible without expanding their parent blocks, and the selected-proxy count excludes direct
- **AND** Enter on a shortened value reveals its full safe text

#### Scenario: Solver identity
- **WHEN** the configured solver name is FlareSolverr or Byparr
- **THEN** the row shows that safe name beside Solver
- **AND** other names receive stable numbered labels without exposing endpoints

#### Scenario: Secret fields
- **WHEN** proxy endpoints contain credentials or capture contains cookie or authorization headers
- **THEN** presentation omits endpoints, credentials and nonportable headers in both collapsed and expanded rows

### Requirement: Automatic fetch-method discovery by URL

Discover SHALL accept URL-only discovery and reject removed command and plan flags. The default complete ladder SHALL try every eligible route for plain, TLS profiles, configured solvers and browser even after success or refusal. HTTP selection SHALL try only plain after normal header capture, without solver preparation. Success requires matching nonempty 2xx content without a challenge. Safety, content checks, redaction, budgets and cancellation SHALL remain enforced.

#### Scenario: All methods work

- **WHEN** default complete discovery receives matching plain content
- **THEN** discovery still tries fingerprint, every configured solver and browser

#### Scenario: Plain is enough

- **WHEN** a plain request in default complete discovery returns real content
- **THEN** the CLI reports plain success and continues through every eligible later method, including browser

#### Scenario: Browser headers are enough

- **WHEN** at least one route is eligible
- **THEN** discovery SHALL intercept and abort a Chromium navigation using real headed Chromium when available, with ordinary headless fallback and headed-only capture with --headed before the first source request and reuse its User-Agent and any available Accept and Accept-Language values on plain and fingerprint attempts
- **AND** if capture fails or the user agent is absent or the Go default, discovery SHALL report headers_unavailable with zero source attempts

#### Scenario: Fingerprint is enough

- **WHEN** plain returns no matching content without an access refusal but a fingerprinted request returns real content
- **THEN** the CLI reports the fingerprinted method and includes a per-success Operation and replay command with `tls_fingerprint`, then continues

#### Scenario: Refusal is not success

- **WHEN** a method returns a 401/403 status, a Cf-Mitigated challenge, or a recognized challenge body
- **THEN** that method SHALL NOT count as successful and discovery SHALL continue with the next route or method

#### Scenario: Proxies precede direct

- **WHEN** configured proxy routes are selected for discovery and a method does not succeed
- **THEN** that method SHALL be tried through eligible selected proxies, followed by direct access only when direct_last is enabled

#### Scenario: Full browser is required

- **WHEN** only a Chromium request returns real content
- **THEN** the CLI reports the browser method

#### Scenario: Exact content check

- **WHEN** `--contains` is supplied and a method's body does not contain that text
- **THEN** that method SHALL NOT count as successful

#### Scenario: Discovery uses shared bounds

- **WHEN** the overall budget or cancellation is reached
- **THEN** discovery does not start another stage and reports why it stopped

#### Scenario: Public report excludes query

- **WHEN** a result is reported for a URL with a public query or fragment
- **THEN** text and JSON omit those values and the report omits the replay command

#### Scenario: Solver is local reference only

- **WHEN** a solver-owned reference is explicitly selected with --control-fixture
- **THEN** both endpoints must be loopback and the operator must confirm the fixture before any network call
- **AND** a solver result has no replayable Operation

#### Scenario: Discovery on a Linux server

- **WHEN** --headed is selected and no display is available or the native headed Chromium launch fails on Linux
- **THEN** discovery SHALL try an isolated Xvfb display before giving up, without counting browser preparation as a source attempt
- **AND** Chromium SHALL close after header preparation and reopen for the browser fetch after every earlier method, including successes, only when browser candidates are selected

### Requirement: Live discovery output

Default foreground interactive discovery SHALL use a tview TreeView on tcell, preserving output safety, requests and exit status. It SHALL retain independent expansion and focus across updates, support mouse and keyboard navigation and return automatically on completion. Automated output SHALL NOT wait for input. Ctrl+C and terminal loss SHALL release terminal resources.

#### Scenario: Inspect stages during and after discovery

- **WHEN** an operator clicks Proxies, Headers, Attempts or an attempt during work
- **THEN** only that block toggles, visible markers update and subsequent progress preserves selection and expansion
- **AND** wheel, arrows, Enter and resize remain available while discovery runs

#### Scenario: Automation and cancellation

- **WHEN** discovery uses --json, -v, -vv, redirected stdin or stdout, background execution or TERM=dumb
- **THEN** it SHALL NOT start the tree or wait for input and SHALL preserve output and exit status
- **AND** --auto-exit SHALL finish an interactive run without waiting, Ctrl+C SHALL cancel work, terminal modes SHALL be restored and NO_COLOR SHALL disable color

#### Scenario: Safe completed commands

- **WHEN** discovery completes with safe matching HTTP 200 variants
- **THEN** it shows one numbered row per attempt with method, verdict and elapsed time; eligible matching HTTP 200 attempts offer j JSON while active. Exit prints a compact summary, the preferred safe operation if available and the report location
- **AND** bodies, cookies, credentials, query strings and terminal or widget markup injection SHALL NOT appear in display data

#### Scenario: Default concise result

- **WHEN** discovery finishes without a verbosity flag
- **THEN** the live tree shows proxy counts with a visible Selected child listing names, header state with visible portable header child rows and every started attempt with ordinal/eligible total, method, status/verdict and elapsed time
- **AND** redirected text retains the existing concise proxy count, matching methods and stop reason without attempts or commands

#### Scenario: Attempt progress

- **WHEN** discovery runs with `-v`
- **THEN** text reports each started attempt and its outcome and ends with the concise result without header values or replay commands

#### Scenario: Full safe details

- **WHEN** discovery runs with `-vv`
- **THEN** text retains full safe attempt details, proxy aliases, captured headers and serve curl commands without exposing bodies, cookies or URL query values

#### Scenario: JSON with verbosity

- **WHEN** discovery runs with `--json` and any verbosity flag
- **THEN** it emits only the unchanged structured report with no terminal controls or text progress

#### Scenario: Interrupted run after a match

- **WHEN** a method matched but discovery later stops on budget, cancellation or an unsafe method
- **THEN** text identifies the match and the stop reason and the command still returns nonzero

#### Scenario: An attempt takes time

- **WHEN** an interactive discovery attempt takes time
- **THEN** the CLI updates the current method and elapsed time in place, showing safe route and phase with expanded details or verbosity
- **AND** redirected text and JSON do not show live updates or terminal controls

#### Scenario: Default interactive progress

- **WHEN** discovery runs without verbosity or JSON in an interactive terminal
- **THEN** proxy counts and header state remain visible above completed numbered attempt rows and current activity, with proxy names and portable header child rows initially visible, safely shortened with full values on Enter
- **AND** every update fits strictly inside the current terminal width after resizing
- **AND** completion, failure and cancellation restore the previous screen and cursor and print the permanent report

#### Scenario: Operator reads a verdict

- **WHEN** attempts return HTTP 403, matched HTTP 200, HTTP 429 or timeout
- **THEN** their rows show distinct readable Forbidden, Matched, Rate limit and Timeout verdicts without depending on color
- **AND** mismatched HTTP 200 responses show Mismatch and never acquire a replay command

#### Scenario: Details and terminal ownership

- **WHEN** stdin and stdout are interactive terminals and the operator presses `d` during discovery
- **THEN** safe details expand or collapse in place with a visible expansion marker
- **AND** completion exits automatically and Ctrl+C restores the original terminal modes without waiting for input
- **AND** redirected stdin is never read

#### Scenario: Eligible total changes

- **WHEN** a selected proxy becomes unavailable during an attempt
- **THEN** unsupported methods and remaining attempts through the unavailable route are excluded from the displayed total

#### Scenario: Presentation boundary

- **WHEN** diagnostic execution publishes progress
- **THEN** it uses typed events through a narrow observer without presentation-mode branches
- **AND** a focused presentation package receives safe display data without raw operations, bodies, cookies or secret headers

#### Scenario: Commands do not expose collapsed details
- **WHEN** an attempt is collapsed
- **THEN** its safe route alias is visible when space permits and its addresses remain hidden, clipboard hints stay visible when space permits without a duplicate command row, and NO_COLOR suppresses color
- **AND** a narrow screen shows the status and a footer hint rather than a truncated command

#### Scenario: Local replay storage fails
- **WHEN** the legacy storage location is missing or unwritable
- **THEN** discovery does not access it and still offers safe JSON independently of legacy storage
