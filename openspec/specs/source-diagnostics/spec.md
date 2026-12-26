# source-diagnostics Specification

## Purpose

Defines bounded URL discovery of every eligible fetch method, safe attempt outcomes and per-success replay commands for an authorized source

## Requirements

### Requirement: Stop safely without side effects

Discovery SHALL keep the initial request GET, allow page-initiated browser POST, and block other unsafe methods. Main-document 401/403 or challenges SHALL be refusals that continue discovery. Subresource and selected nested-response refusals SHALL NOT become main-document refusals. Child targets SHALL remain guarded.

#### Scenario: Protection returned a refusal

- **WHEN** any attempt receives 401/403 or a challenge on the main document
- **THEN** the attempt is a refusal and all eligible remaining methods continue

#### Scenario: A subresource was refused

- **WHEN** the document returns 2xx but a subresource or iframe returns 401/403 or a challenge
- **THEN** the refusal SHALL NOT count as a document refusal

#### Scenario: A selected nested response was refused

- **WHEN** the document returns 2xx but a nested selected response returns 401/403 or a challenge
- **THEN** the document refusal decision SHALL remain based on the main document

### Requirement: Browser TLS fingerprint before browser launch

Discovery SHALL try tls_fingerprint after plain and before cloudflare solvers and browser. A successful fingerprint attempt SHALL include an Operation retaining tls_fingerprint and its replay command.

#### Scenario: Fingerprinted plain case precedes browser

- **WHEN** discovery starts with eligible routes
- **THEN** fingerprinted requests run before browser regardless of plain success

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

### Requirement: Ordered discovery verdicts

Discovery SHALL retain every started attempt in order with method, safe route, source status and stable outcome. Verbose and JSON reports SHALL include the safe Operation and service curl for each eligible success. Interactive output SHALL offer copy actions on the attempt row. Reports SHALL hide raw errors, bodies, cookies, secrets and URL parameters. Redacted URLs and solver-owned references SHALL have no commands. Budget, cancellation and unsafe stops SHALL remain nonzero after success.

#### Scenario: Multiple successes

- **WHEN** plain and browser succeed
- **THEN** both attempts and their individual service commands are retained

#### Scenario: First request succeeds

- **WHEN** plain returns matching non-empty 2xx content
- **THEN** the successful plain attempt is recorded and all eligible later methods still run

#### Scenario: Failed attempts remain visible

- **WHEN** earlier methods return empty content, mismatched content, another source status, error, refusal or timeout before a successful method
- **THEN** their individual safe outcomes remain visible before the successful entry

#### Scenario: Stopped methods are not failures

- **WHEN** budget or cancellation stops the run
- **THEN** only started methods appear and the final stopping reason is retained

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

### Requirement: Diagnostic attempt count removal

The discover CLI SHALL reject --max-attempts. Configuration SHALL reject diagnose.max_attempts and effective configuration SHALL omit it. Discovery SHALL impose no attempt-count cap and SHALL try every eligible method and route until exhaustion, budget, cancellation or an unsafe stop.

#### Scenario: Removed CLI option

- **WHEN** discover receives --max-attempts
- **THEN** it rejects the unknown flag before network activity

#### Scenario: Removed configuration setting

- **WHEN** configuration contains diagnose.max_attempts
- **THEN** it rejects the unknown field before network activity

#### Scenario: Discovery exhausts candidates

- **WHEN** the budget permits executing all available discovery candidates
- **THEN** discovery tries every supported candidate, including after successes, without an attempt-count stop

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

### Requirement: configure-diagnostic-limits-in-files
Discover SHALL take budgets, request timeouts and automatic route limits from configuration only. Only the standard user file may override shipped diagnose settings. No path override is accepted. Serve and fetch SHALL retain their existing flags.

#### Scenario: Consumer contract
- **WHEN** a caller supplies --budget, --timeout-ms, --idle-timeout-ms , --config or --proxy-config to discover
- **THEN** the command fails before starting any request

### Requirement: check-discovery-proxies

With a proxy limit, discovery SHALL probe distinct configured endpoints concurrently within the run budget without contacting the source. It SHALL select responsive routes in alias order and report unavailable aliases separately. When all proxies fail and direct_last permits direct, discovery SHALL run every eligible direct method. Without that permission no direct request is allowed.

#### Scenario: Consumer contract

- **WHEN** all configured proxy endpoints are unreachable and direct_last=true
- **THEN** the report shows unavailable aliases and the full direct ladder, even after success or refusal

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

### Requirement: Internal omnibox UI target exception

Diagnostics SHALL exclude a newly attached target from child_target_blocked only when its type is browser_ui and its URL is exactly chrome://omnibox-popup.top-chrome/omnibox_popup_aim.html. This exception SHALL apply even when WaitingForDebugger is true, without resuming the UI target. Diagnostics SHALL preserve blocking for all other newly attached targets, including pages, popups, workers, unknown types and browser_ui targets with other URLs.

#### Scenario: Chromium attaches its omnibox UI

- **WHEN** a static local HTML diagnostic receives an attached browser_ui target with the exact internal omnibox URL and WaitingForDebugger true
- **THEN** the UI attachment does not cause child_target_blocked and the diagnostic can complete

#### Scenario: A page uses the internal URL

- **WHEN** a newly attached page or unknown target uses the internal omnibox URL
- **THEN** the existing child target guard still blocks it

#### Scenario: Another browser UI URL

- **WHEN** a newly attached browser_ui target has a different URL
- **THEN** the existing child target guard still blocks it

### Requirement: discover-cloudflare-pass

Discovery SHALL try each configured solver in order on each eligible route over HTTP, then over TLS fingerprint, before Chromium. Only matching source content proves success. Each successful operation SHALL identify the solver and include the fingerprint when used. Solver attempts SHALL use eligible proxy routes as well as direct routes, and SHALL NOT run inside Chromium. The control fixture remains independent

#### Scenario: Two solvers succeed

- **WHEN** both solvers return passes that fetch matching content
- **THEN** both successes are reported and browser is attempted afterwards

#### Scenario: Cloudflare is enough

- **WHEN** plain and fingerprinted attempts return no matching content and a configured solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare success with a plain operation naming the solver, then continues to the next solver and browser

#### Scenario: A later solver wins

- **WHEN** the first configured solver fails to solve and a later solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare success with the later solver's name and continues through all remaining solvers and browser

#### Scenario: Solver through a proxy route

- **WHEN** a configured proxy route is selected and a solver returns a pass that fetches matching content through that route
- **THEN** discovery reports the cloudflare success naming the solver and the route, then continues through the remaining solvers and browser

#### Scenario: Solve does not prove the fetch

- **WHEN** a solver replies ok but the pass-applied fetch does not return matching 2xx content without a challenge
- **THEN** the cloudflare method SHALL NOT count as successful and discovery tries the next solver

#### Scenario: Cloudflare is refused

- **WHEN** the pass-applied request returns 401/403, a Cf-Mitigated challenge or a recognized challenge body
- **THEN** the attempt is recorded as a refusal and discovery continues to the next solver and then to browser

#### Scenario: Browser is not solved

- **WHEN** only Chromium returns matching content
- **THEN** discovery reports browser and does not apply a solver pass to browser

### Requirement: real-solver-target

Discovery SHALL try every ordered diagnose.solvers endpoint, or the single --flare-solverr override, against the real target. Shipped defaults SHALL set budget to 5m and list flaresolverr at http://127.0.0.1:8191 then byparr at http://127.0.0.1:8192. An empty override SHALL disable solvers. Explicit control fixtures SHALL require loopback source and solver endpoints without replay. Solver timeout, retries and backoff SHALL use shipped serve defaults.

#### Scenario: Default solver list

- **WHEN** no solver override is provided
- **THEN** discovery tries flaresolverr then byparr before browser

#### Scenario: Solver against a real source

- **WHEN** a caller supplies `--url https://example.com/ --flare-solverr http://127.0.0.1:8191` without `--control-fixture`
- **THEN** discovery runs the cloudflare method against the real target using that single endpoint

#### Scenario: Configured solver default

- **WHEN** `diagnose.solvers` lists several named endpoints and a caller supplies `--url https://example.com/` without `--flare-solverr`
- **THEN** discovery runs the cloudflare method trying every solver in list order, even after success

#### Scenario: Control fixture stays restricted

- **WHEN** a caller supplies `--control-fixture`
- **THEN** both solver and source must be loopback, as before, and the solver-owned reference runs without producing a replayable Operation

### Requirement: Combined URL body conditions

URL discovery SHALL accept repeated --contains, --not-contains, --matches and --not-matches conditions with AND semantics. Substring checks SHALL be case-sensitive and regular expressions SHALL use Go regexp semantics against the response body. Every discovery method SHALL use these conditions. A mismatch SHALL record content_mismatch and continue discovery. Refusals, empty bodies, route behavior SHALL retain their existing rules.

#### Scenario: Mixed conditions fail

- **WHEN** a nonempty successful response violates multiple conditions
- **THEN** the attempt reports the first violated condition in command-line order as its flag and one-based occurrence within that flag
- **AND** progress, text and the additive JSON attempt field content_check_failed contain only this label, never condition values

#### Scenario: All conditions pass

- **WHEN** every supplied condition matches a nonempty successful response
- **THEN** discovery records a success with a replay command and executes every remaining eligible candidate

#### Scenario: Invalid conditions

- **WHEN** a condition is empty, a regular expression is invalid, or conditions accompany --print-config
- **THEN** the command fails before network activity without exposing condition values

### Requirement: Continue URL discovery after browser guards

URL discovery SHALL retain unsafe_method_blocked and child_target_blocked as unsuccessful attempt outcomes and SHALL stop on unsafe_method_blocked and continue after child_target_blocked through every remaining eligible route until budget expiry, cancellation or exhaustion. A guarded attempt SHALL NOT select a method or export an Operation. Exhaustion without success SHALL report no_match. Browser protections and route eligibility SHALL remain enforced.

#### Scenario: Blocked proxy attempt precedes direct success

- **WHEN** a browser attempt through a selected proxy triggers a child-target guard and a later permitted direct browser route returns matching content
- **THEN** the blocked attempt remains visible with its guard outcome and the later browser route is selected successfully
- **AND** a DELETE blocked by the method guard never reaches the local fixture

#### Scenario: All remaining browser routes are blocked

- **WHEN** every remaining eligible browser attempt triggers a child-target guard within the shared budget
- **THEN** all blocked outcomes remain visible, no method or Operation is selected and discovery ends with no_match

### Requirement: Page POST requests during URL discovery

The browser attempt of `discover --url` SHALL allow page-initiated POST without address lists, opt-in flags or confirmation, while its initial request remains GET. Other method and child-target guards, refusal handling, cancellation, deadlines and progression SHALL remain unchanged. Help, documentation and skill SHALL warn callers about repeated actions. Request and response content SHALL NOT be logged.

#### Scenario: Rendering requires a page POST

- **WHEN** a URL discovery browser page sends a POST to obtain the desired content
- **THEN** the POST reaches the source and the resulting rendered content can qualify the browser attempt
- **AND** no address list, flag or confirmation is required

#### Scenario: Removed plan option is rejected

- **WHEN** a caller supplies a removed --plan option
- **THEN** the command is rejected before any source or browser request

#### Scenario: Other browser methods remain blocked

- **WHEN** a URL discovery page initiates a DELETE request
- **THEN** the request is blocked, the attempt reports unsafe_method_blocked and discovery stops with that reason

#### Scenario: Discovery repeats an action

- **WHEN** more than one browser attempt executes a page action
- **THEN** the caller accepts the risk of repeated actions as documented in help, documentation and skill

### Requirement: Positional discovery URL

The primary form SHALL be `hobot discover <url> [options]`, with options before or after one URL and option-value association and content-condition order preserved. `--url <url>` and `--url=<url>` SHALL remain alternatives. Missing, extra, repeated, mixed or invalid targets and unknown or removed options SHALL fail before requests without exposing values. Existing URL validation, redaction, methods and progress SHALL remain unchanged.

#### Scenario: Options surround the address

- **WHEN** a caller supplies `hobot discover -v <url> --contains marker --json`
- **THEN** discovery uses that target and applies every option in order

#### Scenario: Legacy address option

- **WHEN** a caller supplies exactly one `--url <url>` or `--url=<url>` without a positional address
- **THEN** discovery uses the same validation and behavior as the positional form

#### Scenario: Ambiguous or unsafe targets

- **WHEN** a caller supplies extra addresses, repeated URL flags, mixed forms, credentials, secret parameters or an invalid URL
- **THEN** discovery fails before requests without printing supplied values

#### Scenario: Missing target

- **WHEN** a caller starts discovery without any target
- **THEN** the command fails with guidance to the positional form and help

#### Scenario: Informational invocation

- **WHEN** a caller requests `--help` or `--print-config` without an address
- **THEN** the command succeeds without requests and configuration remains redacted
- **AND** content checks cannot accompany `--print-config`

#### Scenario: Removed option after the address

- **WHEN** a caller supplies a removed or unknown option after the positional address
- **THEN** the command fails before requests without exposing option values

### Requirement: Factual discovery presentation
Text reports SHALL distinguish successful results from reasons for stopping. A series containing only timeouts SHALL report the timeouts without claiming a content mismatch. Mixed failures SHALL retain their outcome counts. Existing JSON fields and codes SHALL remain unchanged.

#### Scenario: Three timeouts without responses
- **WHEN** all three attempts time out without a source status
- **THEN** text reports three timed-out attempts and does not claim that responses failed content checks

#### Scenario: Success before cancellation
- **WHEN** discovery has a successful result before cancellation or budget exhaustion
- **THEN** text retains the success and separately describes the stopping reason

### Requirement: Narrow terminal discovery report
At 24 columns the interactive report SHALL retain the HTTP status for each completed method. Method labels MAY be shortened, and ordinals and elapsed time MAY be omitted at narrow widths to preserve status and method. Safe JSON SHALL be available through explicit clipboard actions and expanded details while discovery runs. Resizing SHALL preserve native mouse, keyboard, layout and scrolling behavior.

#### Scenario: Resize completed report
- **WHEN** the live report with completed attempts is resized from a wide display to 24 columns
- **THEN** success and refusal HTTP statuses remain visible and the footer retains a stop hint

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

### Requirement: Explicit safe clipboard actions

For eligible matching HTTP 200 attempts, the terminal clipboard SHALL receive compact Operation JSON only via j or Copy JSON. It SHALL come from the same safe exported Operation used by JSON and verbose reports. Redacted URLs and unsafe or hidden data SHALL NOT be copyable. Expanded details SHALL wrap pretty JSON without truncation. NO_COLOR and native selection SHALL remain supported.

#### Scenario: Copy a successful attempt
- **WHEN** an operator selects a safe matching HTTP 200 attempt and presses j
- **THEN** the clipboard receives its actual Operation JSON

#### Scenario: Resizing while inspecting an attempt
- **WHEN** the selected detail line is rewrapped after a width change
- **THEN** the same attempt remains selected and its copy actions still target that attempt

#### Scenario: No implicit clipboard writes
- **WHEN** discovery updates, resizes, expands or exits
- **THEN** it does not write the clipboard

#### Scenario: Inspect or copy without shortcuts
- **WHEN** an operator expands an eligible attempt
- **THEN** Copy JSON SHALL be available by click or Enter without opening the payload
- **AND** JSON SHALL start collapsed and expand without clipboard writes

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

### Requirement: Discover confirmed HTTP redirect targets
Discovery SHALL resume transport search at a confirmed final HTTP redirect URL, including earlier candidates tried only on the original URL. It SHALL test each method, solver and route at most once per URL. Existing safety guards, limits and stops SHALL remain enforced. It SHALL NOT infer URLs or edit client configuration. Successful replays SHALL use the tested final URL. Reports SHALL show redacted initial URLs, response chains and final URLs.

#### Scenario: Later transport discovers a redirect
- **WHEN** a later method completes an HTTP redirect chain to a new URL
- **THEN** eligible earlier methods are tested on that URL without repeating candidates already tested there

#### Scenario: Redirect fails
- **WHEN** a redirect chain errors or loops
- **THEN** discovery does not adopt an unconfirmed final URL

#### Scenario: An earlier target already succeeded
- **WHEN** a later method confirms a redirect to a new target after an earlier success
- **THEN** previous-target attempts remain in history as superseded without replay operations or commands
- **AND** the selected method, operation and completion hints describe only the current target

### Requirement: Active discovery time and solver attempts
Interactive discovery SHALL refresh active row elapsed time during waits without events. Solver rows SHALL show the actual one-based solver attempt and configured total, preserving a single elapsed timer across all retries and backoffs

#### Scenario: Silent solver retry
- **WHEN** a solver waits without progress events and subsequently retries
- **THEN** the active row timer continues to advance and the solver attempt changes from 1/3 to 2/3 when the next solver call starts

### Requirement: Skip the current discovery candidate
Interactive discovery SHALL provide a clickable Skip control on the left directly below the visible tree and s shortcut while a candidate is active. Skip SHALL cancel only that candidate, including all pending solver retries and backoffs, record skipped without a replay operation, and continue to the next eligible candidate. Completed candidates SHALL remain unchanged. Global cancellation and budget expiry SHALL retain their existing meaning

#### Scenario: Keep Skip near the attempt
- **WHEN** an attempt runs in a tall terminal
- **THEN** Skip appears immediately below the last visible tree row and remains available on the last line when the tree overflows

#### Scenario: Skip solver backoff
- **WHEN** the operator clicks Skip or presses s during a solver call or backoff
- **THEN** that candidate ends as skipped without further retries and discovery proceeds

#### Scenario: Skip outside a candidate
- **WHEN** the operator presses s during preparation or after a candidate finishes
- **THEN** no candidate or global discovery context is cancelled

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

### Requirement: Browser OPTIONS in URL discovery
URL discovery SHALL permit browser OPTIONS requests, including CORS preflights. It SHALL independently check each following request without expanding the initial GET or non-browser method policy.

#### Scenario: Safe preflight
- **WHEN** a page requests a cross-origin GET requiring a preflight
- **THEN** the browser may send OPTIONS and the permitted GET

#### Scenario: Preflight does not authorize a write
- **WHEN** the server permits DELETE in a preflight response
- **THEN** discovery blocks the DELETE before transmission and reports unsafe_method_blocked

### Requirement: Ordinary HTTP discovery follows service proxy selection

For a plain HTTP operation without a named proxy, solver or TLS profile, discovery SHALL use the same environment proxy selection as the ordinary service transport, including redirects. The direct route label SHALL indicate the absence of a named proxy. Exported direct operations SHALL include an explicit empty proxy string so replay bypasses automatic rotation. Named proxies SHALL take precedence over environment settings.

#### Scenario: An environment proxy refuses a request

- **WHEN** the default transport selects an environment proxy that returns HTTP 403 while the source would return HTTP 200 directly
- **THEN** plain discovery reports source status 403 and refusal without offering a successful operation

#### Scenario: An environment exclusion applies

- **WHEN** NO_PROXY excludes the source from proxying
- **THEN** ordinary plain discovery and replay in the same environment both contact the source directly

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

### Requirement: Refusal classification is independent of request admission

Within an active diagnostic attempt, a previously observed refusal SHALL NOT block a later request that passes the existing request guards. Refusal classification SHALL remain sticky and SHALL NOT become success after a later permitted response. Initial GET, method restrictions including sticky unsafe state, child-target guards, cancellation and deadlines SHALL remain enforced. This SHALL NOT add retries, challenge waits, identity changes or changes to solvers, timeouts or /fetch.

#### Scenario: An error page loads an ordinary resource

- **WHEN** a headless or headed browser diagnostic receives a main-document refusal with an ordinary same-page resource
- **THEN** the permitted resource is requested and the attempt remains a refusal without a successful Operation

#### Scenario: An allowed HTTP request shares a refused trace

- **WHEN** a diagnostic HTTP request records a refusal and a separate permitted request uses the same trace
- **THEN** the second request reaches its fixture while the trace retains the refusal

#### Scenario: An unsafe method was observed

- **WHEN** a browser diagnostic has blocked an unsafe method
- **THEN** later requests remain blocked regardless of any refusal state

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

### Requirement: Synchronous HTTP discovery endpoint
The service SHALL accept POST /discover with one strict JSON object containing required safe http(s) url, optional transport equal to http (the default), optional integer proxy_limit from 0 through 256, and optional nonempty string contains and matches predicates. Predicates SHALL use CLI substring and Go regexp semantics with AND. Unknown, duplicate, null, malformed and extra JSON values SHALL fail before I/O without echoing supplied values.

#### Scenario: Service-owned route selection
- **WHEN** proxy_limit is omitted
- **THEN** discovery inherits diagnose.proxy_limit from the service profile and its direct_last setting
- **AND** an absent effective limit selects direct only, zero selects all responsive distinct proxies, and positive limits bound the selected proxy count

#### Scenario: Completed discovery
- **WHEN** all selected HTTP candidates complete
- **THEN** the response contains only proxies (an array of successful aliases) and direct (a boolean)
- **AND** superseded attempts do not count and a completed run with no matching responses returns an empty array and false

#### Scenario: Infrastructure or interruption failure
- **WHEN** capture, shared admission, all route transports, budget or cancellation prevents completion
- **THEN** the service returns a sanitized error with a non-success HTTP status; budget, cancellation and shared admission failures remain errors even after an earlier match
- **AND** upstream refusal, non-2xx, empty content and predicate mismatches remain completed nonmatches

#### Scenario: Shared service resources
- **WHEN** discovery overlaps another service operation
- **THEN** operation capacity, Chromium capacity, host admission and proxy occupancy remain shared with fetch
- **AND** diagnostic deadlines extend the response write deadline to cover the configured budget

#### Scenario: Diagnostic implementation reuse
- **WHEN** a valid discovery request runs
- **THEN** it uses existing plain diagnostics, safe header capture, content checks, confirmed redirects and redaction under service defaults, budget and cancellation
- **AND** it does not read external profiles, invoke a CLI, write report files, prepare solvers or navigate browser candidates

#### Scenario: An individual proxy fails
- **WHEN** a selected proxy fails but another current route completes its source exchange
- **THEN** discovery skips the failed route and preserves the other route results, as the CLI does
