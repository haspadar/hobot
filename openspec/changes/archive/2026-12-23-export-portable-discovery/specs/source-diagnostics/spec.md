## MODIFIED Requirements

### Requirement: Automatic fetch-method discovery by URL

The discover CLI SHALL accept URL-only discovery and reject the old command and plan flags. It SHALL try every eligible route for plain, tls_fingerprint, each configured cloudflare solver, then browser, even after success or refusal. Success requires matching nonempty 2xx content without a challenge. Budget, cancellation and unsafe methods SHALL stop execution. Existing content checks, child-target guards, route eligibility, header preparation and redaction SHALL remain enforced.

#### Scenario: All methods work

- **WHEN** plain returns matching content
- **THEN** discovery still tries fingerprint, every configured solver and browser

#### Scenario: Plain is enough

- **WHEN** a plain request returns real content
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
- **AND** Chromium SHALL close after header preparation and reopen for the browser fetch after every earlier method, including successes

### Requirement: Explicit diagnostic browser mode
Ordinary discovery SHALL prefer real headed header capture, using private Xvfb on Linux when needed, with headless fallback within its deadline. Explicit --headed SHALL remain headed-only. Capture SHALL abort before source transmission. Browser stages SHALL keep native headers. Default container discovery SHALL independently try both modes per eligible route, exporting browser_mode. API mode validation, service defaults, budgets, cancellation and unsafe stops SHALL remain unchanged.

#### Scenario: Default discovery without a display
- **WHEN** a default container run reaches both browser stages
- **THEN** report separate browser and browser_headed attempts and prefer headless on otherwise equal routes

#### Scenario: Headed display unavailable
- **WHEN** a private Linux display cannot be started
- **THEN** the headed attempt fails without falling back to headless

#### Scenario: Replay mode compatibility
- **WHEN** a caller omits browser_mode
- **THEN** the service keeps its configured browser behavior

#### Scenario: Explicit headed compatibility
- **WHEN** the operator supplies --headed
- **THEN** preserve headed capture and the headed-only browser stage

### Requirement: Persistent discovery results
Foreground discovery SHALL return automatically after completion or Ctrl+C, retaining safe proxy and header summaries, all started attempt rows, a compact summary and at most one API operation for the current target in scrollback. Each run SHALL atomically replace a private report at `/tmp/hobot.json` by default, respecting custom temporary directories

#### Scenario: Report location
- **WHEN** an interactive run completes or is interrupted
- **THEN** save safe history and outcomes without curl commands and print the path after a blank line with an emphasized Report label, or indicate a write failure

#### Scenario: Unavailable report path
- **WHEN** an unrelated file or directory occupies the short filename in shared temporary storage
- **THEN** try a stable user-specific fallback and display the actual saved path

#### Scenario: Proxy takes precedence
- **WHEN** a direct HTTP request and a proxied headed Chromium request both match
- **THEN** the proxied match determines the recommended method and its route remains in both the final JSON and the private report

#### Scenario: Least expensive successful method
- **WHEN** multiple current operations in the preferred route class succeed
- **THEN** prefer HTTP, TLS fingerprint, configured solvers in discovery order, then Chromium, preserving the first equal candidate

#### Scenario: Interrupted discovery
- **WHEN** the operator interrupts an active solver
- **THEN** retain all previous rows and the cancelled row in scrollback and in the report without waiting for another key

#### Scenario: A match needs URL redaction
- **WHEN** no matching operation can be replayed because the tested URL was redacted
- **THEN** the terminal identifies a template with an invalid URL placeholder and the private report omits replay operations for redacted URLs

#### Scenario: No eligible operation
- **WHEN** every candidate failed, was skipped or was superseded
- **THEN** print the outcome and report path without a recommendation

#### Scenario: Copy the selected API operation
- **WHEN** an eligible match is printed after the terminal is restored
- **THEN** its JSON SHALL use two-space indentation and terminal syntax colors without line prefixes, remain selectable in scrollback, and contain no color escapes when NO_COLOR is set
- **AND** the final JSON SHALL equal the selected safe API operation or its redacted template, retaining the proxy alias, useful captured headers, browser mode, method and required solver timeout deviations while omitting inherited request_defaults and diagnostic retry suppression, without exposing proxy endpoints or credentials
- **AND** the private report SHALL keep the portable safe client operation or a separate operation_template with an invalid URL placeholder for a redacted match
- **AND** machine output and per-attempt copy actions SHALL use the same portable operation contract

### Requirement: Independent solver and source time allowances
Cloudflare discovery SHALL bound each solver call to 20 seconds and reserve configured attempts, backoffs and the source request timeout under the shared budget and cancellation. The source SHALL receive its request timeout after solving. Replay SHALL export the combined allowance capped at 300000ms only when different from the inherited request timeout; otherwise service defaults apply. Ordinary methods and control fixture deadlines SHALL remain unchanged.

#### Scenario: Solver takes longer than the request timeout
- **WHEN** a loopback solver succeeds after the request timeout but within its own limit
- **THEN** discovery can fetch the source with its full request allowance and export a replayable success

#### Scenario: Shared budget expires during solving
- **WHEN** the shared budget expires or the caller cancels during solver work
- **THEN** discovery stops solver work and retains the existing stopping reason

#### Scenario: Discovery limits each solver call
- **WHEN** discovery starts a solver attempt
- **THEN** the client deadline and the requested solver timeout are 20 seconds or less
- **AND** the service retains its configured timeout for independently submitted operations

#### Scenario: Solver retries require explicit configuration
- **WHEN** a solver returns a temporary failure during discovery
- **THEN** the row ends after one call by default, both directly and through a proxy
- **AND** diagnose.solver_attempts accepts one to three calls per row independently of service retries


### Requirement: Safe route labels
Collapsed interactive rows SHALL omit proxy aliases and endpoints. Solver labels SHALL use bounded safe names with distinct numbered fallbacks. The collapsed proxy summary SHALL contain counts only. Label formatting SHALL NOT alter request or portable-export semantics, colors or native interaction.

#### Scenario: Solver identity
- **WHEN** the configured solver name is FlareSolverr or Byparr
- **THEN** the row shows that safe name beside Solver
- **AND** other names receive stable numbered labels without exposing endpoints


## ADDED Requirements

### Requirement: Portable discovery operations
All new discovery exports SHALL omit inherited request_defaults and diagnostic retry:false across stdout, clipboard, curl, report operations and templates. Required deviations, routes, modes, methods and safe headers SHALL remain. Clients SHALL inherit normal service defaults and retries. Diagnostic execution, ordinary fetch serialization of explicit values, redaction and pre-existing report files SHALL remain unchanged.

#### Scenario: Configured diagnostic defaults
- **WHEN** discovery succeeds with custom request_defaults
- **THEN** every exported client operation omits timeout_ms and idle_timeout_ms inherited from those defaults and diagnostic retry:false
- **AND** JSON decoding and remarshal does not reintroduce omitted fields

#### Scenario: Solver allowance
- **WHEN** a solver success requires a combined allowance different from the inherited request timeout
- **THEN** its portable operation retains that timeout deviation while omitting idle timeout and diagnostic retry suppression

#### Scenario: Existing explicit user operation
- **WHEN** a client serializes an ordinary operation with explicit retry:false or explicit timing values
- **THEN** those values remain unchanged
