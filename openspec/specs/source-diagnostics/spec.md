# source-diagnostics Specification

## Purpose

Defines explicit, bounded CLI diagnostics for an authorized source, separate transport and content checks, and manual export of a portable scenario without secrets

## Requirements

### Requirement: Explicit bounded diagnostics

The CLI SHALL execute only explicitly listed cases sequentially within a shared budget, without automatically selecting a case based on HTTP 200. Plain and browser SHALL use a standard Operation and its validation. A route SHALL be identified as direct or by a specific named proxy; pools are not allowed. Curl SHALL be enabled explicitly as a reference, and FlareSolverr SHALL be invoked only when explicitly selected on a local test fixture as a separate transport

#### Scenario: Compare an authorized source

- **WHEN** the user provides a valid plan with named sets of ordinary headers, browser steps, extraction, and a content check
- **THEN** the CLI executes only the listed cases and reports source status, client status/phase, available redirects, duration, and the content check separately

### Requirement: Stop safely without side effects

Explicit `--plan` diagnostics SHALL allow bodyless GET/HEAD requests without retries, block other browser network methods, and stop the entire series after HTTP 401/403 or a detected challenge on the main document. A failure from a subresource (image, script, stylesheet, iframe) or selected nested response SHALL NOT count as a refusal; the decision SHALL be based on the main document response. The solver SHALL NOT be used as a fallback after a refusal

#### Scenario: Protection returned a refusal

- **WHEN** any case receives 401/403 or a challenge on the main document
- **THEN** all remaining cases, including other routes, headers, and the solver, are skipped

#### Scenario: A subresource was refused

- **WHEN** the document returns 2xx, but a subresource (image, script, stylesheet) or iframe returns 401/403 or a challenge
- **THEN** this refusal SHALL NOT count as a case refusal; the decision SHALL be based on the main document response

#### Scenario: A selected nested response was refused

- **WHEN** the document returns 2xx, but a nested response selected through `response_body` returns 401/403 or a challenge
- **THEN** this refusal SHALL NOT stop the series; the refusal decision SHALL be based on the main document response

### Requirement: Safe report and portable scenario

Reports SHALL NOT expose cookies, response bodies, secret headers, proxy endpoint credentials, or URL query parameters. Export SHALL require explicit selection of a case whose content check succeeded and SHALL create a standard Operation with the proxy specified by name. Non-portable transports SHALL reject export

#### Scenario: Missing selector

- **WHEN** navigation receives 200, but text extraction times out while waiting for the selector
- **THEN** the report retains source status 200 and reports an extraction error separately instead of a network timeout

### Requirement: Browser TLS fingerprint before browser launch

A plain diagnostic case SHALL be able to set `tls_fingerprint` to compare a browser-fingerprinted socket fetch against the default plain transport and Chromium. The guide SHALL place the fingerprinted plain case before the browser case, so a source that checks only TLS/HTTP/2 fingerprints can be resolved without launching Chromium. The exported Operation SHALL retain the field.

#### Scenario: Fingerprinted plain case precedes browser

- **WHEN** a plan lists a plain case with `tls_fingerprint` before a browser case
- **THEN** the fingerprinted case runs first and its result is reported with the same fields as other plain cases

### Requirement: Automatic fetch-method discovery by URL

The diagnose CLI SHALL accept a `--url` mode, mutually exclusive with `--plan`, that discovers the minimal working fetch method for one URL by trying an escalating ladder over the configured routes and stopping at the first success. Each method SHALL use eligible selected routes. Direct access after proxies requires direct_last=true. A refusal or any other failed attempt SHALL be recorded and SHALL NOT stop the ladder.

#### Scenario: Plain is enough

- **WHEN** a plain request returns real content
- **THEN** the CLI reports the plain method and does not fetch the page in a browser

#### Scenario: Browser headers are enough

- **WHEN** at least one route is eligible
- **THEN** discovery SHALL intercept and abort a headed Chromium navigation before the first source request and reuse its User-Agent and any available Accept and Accept-Language values on plain and fingerprint attempts
- **AND** if capture fails or the user agent is absent, headless or the Go default, discovery SHALL report headers_unavailable with zero source attempts

#### Scenario: Fingerprint is enough

- **WHEN** plain returns no matching content without an access refusal but a fingerprinted request returns real content
- **THEN** the CLI reports the fingerprinted method and exports an Operation with `tls_fingerprint`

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

- **WHEN** a solver is explicitly selected as a control fixture
- **THEN** both endpoints must be loopback and the operator must confirm the fixture before any network call
- **AND** a solver result has no replayable Operation

#### Scenario: Discovery on a Linux server

- **WHEN** no display is available or the native Chromium launch fails on Linux
- **THEN** discovery SHALL try an isolated Xvfb display before giving up, without counting browser preparation as a source attempt
- **AND** Chromium SHALL close after header preparation and only reopen for a browser fetch if earlier methods fail

### Requirement: Explicit selection exit status

With `--select NAME --output FILE`, the CLI SHALL return 0 after a complete explicit plan without stops or client failures, successful selected-case checking and export. Other check mismatches SHALL NOT fail selection. Without selection every case SHALL pass. JSON SHALL retain all executed results and stop reasons; failed selection/export SHALL return nonzero.

#### Scenario: Browser succeeds after plain content mismatch

- **WHEN** a loopback JavaScript page returns HTTP 200 to both variants, plain content fails and selected browser extraction passes
- **THEN** export succeeds with mode 0600, exit status is 0 and JSON retains both results

#### Scenario: Selected success cannot hide failure

- **WHEN** the selected case passes but the plan is refused, cancelled, incomplete or has a client failure
- **THEN** the CLI returns nonzero and does not publish an Operation

#### Scenario: Complete-plan mode is preserved

- **WHEN** any case fails its content check and no selection was requested
- **THEN** the CLI returns nonzero and reports all executed cases

### Requirement: Ordered discovery verdicts

URL discovery SHALL retain only executed attempts, in order, as additive `attempts` entries with method, safe route, known source status and a stable outcome code. Text SHALL explain each outcome and the selected method or stopping reason. Reports SHALL NOT include raw errors, response content, URL parameters, or additional header values in attempt summaries. Existing selection and Operation export fields SHALL remain compatible.

#### Scenario: First request succeeds

- **WHEN** plain returns matching non-empty 2xx content
- **THEN** exactly one successful attempt is recorded and Chromium is not launched

#### Scenario: Failed attempts remain visible

- **WHEN** earlier methods return empty content, mismatched content, another source status, error, refusal or timeout before a successful method
- **THEN** their individual safe outcomes remain visible before the successful entry

#### Scenario: Stopped methods are not failures

- **WHEN** budget or cancellation stops the run
- **THEN** only started methods appear and the final stopping reason is retained

### Requirement: Diagnostic plan bounds

The shipped diagnostic default SHALL be a five-minute total budget. Plans SHALL execute every case until completion, refusal, cancellation or budget expiry. Plan size SHALL retain an independent bound of 1..256. The diagnostic user file SHALL override shipped settings. Budget expiry or cancellation SHALL retain nonzero exit and stable stop reasons. These bounds SHALL NOT alter serve, ordinary retry policies or FlareSolverr attempt counts.

#### Scenario: Explicit plans exceed the previous cap
- **WHEN** a valid 256-case plan completes within its budget without refusal or cancellation
- **THEN** all 256 cases execute and no count-based stop reason is emitted

#### Scenario: Upper bound is enforced
- **WHEN** an explicit plan contains zero or more than 256 cases
- **THEN** it is rejected before network activity

### Requirement: Trusted diagnose routes

Diagnose SHALL load os.UserConfigDir()/hobot/diagnose.json, ignoring cwd configuration. Missing user configuration SHALL preserve existing behavior. Invalid user configuration SHALL fail closed. CLI flags SHALL NOT replace the user file.

#### Scenario: Configured route discovery

- **WHEN** diagnose.proxy_limit is set to a value from 1 through 256
- **THEN** discovery selects up to that many responsive distinct endpoints in sorted alias order, appending direct only when direct_last=true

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
- **THEN** diagnose reads it at each startup and rejects conflicts with inline proxies or pools before sending requests

### Requirement: Diagnostic attempt count removal
The diagnose CLI SHALL NOT accept or advertise --max-attempts. Configuration SHALL reject diagnose.max_attempts as unknown and effective configuration SHALL omit it. Diagnostic execution SHALL NOT impose an attempt count limit or report attempt_limit. Discovery SHALL try all available methods and routes until success, exhaustion, a terminal failure, cancellation or budget expiry.

#### Scenario: Removed CLI option
- **WHEN** diagnose receives --max-attempts
- **THEN** it rejects the unknown flag before network activity

#### Scenario: Removed configuration setting
- **WHEN** configuration contains diagnose.max_attempts
- **THEN** it rejects the unknown field before network activity

#### Scenario: Discovery exhausts candidates
- **WHEN** available discovery candidates do not match and the budget permits their execution
- **THEN** discovery tries every supported candidate and reports exhaustion without an attempt count stop

### Requirement: Positive diagnostic proxy limit

An explicitly set diagnose.proxy_limit SHALL be an integer from 1 through 256. If the field is absent, discovery SHALL remain direct-only with no automatic proxy selection, and --print-config SHALL omit the field. direct_last SHALL require a positive proxy_limit.

#### Scenario: Invalid explicit limit

- **WHEN** diagnose.proxy_limit is explicitly set to zero, a negative value, or a value above 256
- **THEN** the configuration is rejected before any requests

#### Scenario: Omitted proxy limit

- **WHEN** proxy_limit is absent and direct_last is disabled, even if proxies are configured
- **THEN** discovery uses only direct and --print-config omits proxy_limit

#### Scenario: Direct last without limit

- **WHEN** direct_last=true but proxy_limit is not set
- **THEN** the configuration is rejected before any requests

### Requirement: keep-diagnostic-proxy-limit-in-config
Only configuration diagnose.proxy_limit SHALL control the proxy count. CLI help SHALL describe direct-only discovery when absent and direct_last opt-in when set.

#### Scenario: Consumer contract
- **WHEN** a caller passes --proxy-limit or --proxy_limit
- **THEN** diagnose rejects the unknown flag before starting discovery

### Requirement: configure-diagnostic-limits-in-files
Diagnose SHALL take budgets, request timeouts and automatic route limits from configuration only. Only the standard user file may override shipped diagnose settings. No path override is accepted. Serve and fetch SHALL retain their existing flags.

#### Scenario: Consumer contract
- **WHEN** a caller supplies --budget, --timeout-ms, --idle-timeout-ms , --config or --proxy-config to diagnose
- **THEN** the command fails before starting any request

### Requirement: check-discovery-proxies
With a proxy limit, discovery SHALL probe distinct configured proxy endpoints concurrently within the run budget without contacting the source. It SHALL limit responsive routes in alias order and report skipped aliases separately. When all proxies fail and direct_last permits direct access, only one plain direct attempt SHALL run. Without that permission no direct request is allowed. No limit and explicit plans retain their existing behavior.

#### Scenario: Consumer contract
- **WHEN** all configured proxy endpoints are unreachable and direct_last=true
- **THEN** the report shows the unavailable aliases and one plain direct source attempt, even if the source refuses it

### Requirement: Live discovery output
Interactive URL discovery SHALL show proxy checks, each active attempt with method, safe route, phase and elapsed time, then its outcome and the final selection or stop reason. It SHALL distinguish upstream refusals from connection failures without relying on color. NO_COLOR SHALL disable color. JSON and redirected output SHALL remain free of terminal controls and live updates.

#### Scenario: An attempt takes time
- **WHEN** an interactive attempt waits for an upstream response
- **THEN** its timer advances before completion and its result appears once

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

The diagnose ladder SHALL insert a `cloudflare` method between `tls_fingerprint` and `browser` when a solver endpoint is configured. The method SHALL try each configured solver in order and stop at the first solved pass. A refusal or failure SHALL NOT stop the ladder. A successful method SHALL export a plain Operation with `cloudflare: true`.

#### Scenario: Cloudflare is enough

- **WHEN** plain and fingerprinted attempts return no matching content and a configured solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare method and exports a plain Operation with `cloudflare: true`

#### Scenario: A later solver wins

- **WHEN** the first configured solver fails to solve and a later solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare method with the later solver's name and continues the ladder until that success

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

In `--url` mode, the solver endpoints SHALL come from the ordered `diagnose.solvers` list, or from the `--flare-solverr` flag when supplied. Each endpoint SHALL name a solver for the real target without requiring `--control-fixture` or loopback addresses. The solver-owned control fixture SHALL remain available only behind explicit `--control-fixture` with loopback endpoints. Solve attempts, timeout and backoff SHALL use the shipped serve defaults; diagnose SHALL NOT add tuning flags.

#### Scenario: Solver against a real source

- **WHEN** a caller supplies `--url https://example.com/ --flare-solverr http://127.0.0.1:8191` without `--control-fixture`
- **THEN** discovery runs the cloudflare method against the real target using that single endpoint

#### Scenario: Configured solver default

- **WHEN** `diagnose.solvers` lists several named endpoints and a caller supplies `--url https://example.com/` without `--flare-solverr`
- **THEN** discovery runs the cloudflare method trying each solver in list order until one succeeds

#### Scenario: Control fixture stays restricted

- **WHEN** a caller supplies `--control-fixture`
- **THEN** both solver and source must be loopback, as before, and the solver-owned reference runs without producing a replayable Operation

### Requirement: Combined URL body conditions

URL discovery SHALL accept repeated --contains, --not-contains, --matches and --not-matches conditions with AND semantics. Substring checks SHALL be case-sensitive and regular expressions SHALL use Go regexp semantics against the response body. Every discovery method SHALL use these conditions. A mismatch SHALL record content_mismatch and continue discovery. Refusals, empty bodies, route behavior and explicit-plan checks SHALL retain their existing rules.

#### Scenario: Mixed conditions fail

- **WHEN** a nonempty successful response violates multiple conditions
- **THEN** the attempt reports the first violated condition in command-line order as its flag and one-based occurrence within that flag
- **AND** progress, text and the additive JSON attempt field content_check_failed contain only this label, never condition values

#### Scenario: All conditions pass

- **WHEN** every supplied condition matches a nonempty successful response
- **THEN** discovery selects the method and does not execute later candidates

#### Scenario: Invalid conditions

- **WHEN** a condition is empty, a regular expression is invalid, or conditions accompany --plan or --print-config
- **THEN** the command fails before network activity without exposing condition values

### Requirement: Continue URL discovery after browser guards

URL discovery SHALL retain unsafe_method_blocked and child_target_blocked as unsuccessful attempt outcomes and SHALL continue through the remaining eligible routes until success, budget expiry, cancellation or exhaustion. A guarded attempt SHALL NOT select a method or export an Operation. Exhaustion without success SHALL report no_match. Browser method and child-target protections, explicit --plan behavior, route selection and other stopping conditions SHALL remain unchanged.

#### Scenario: Blocked proxy attempt precedes direct success

- **WHEN** a browser attempt through a selected proxy triggers a method or child-target guard and a later permitted direct browser route returns matching content
- **THEN** the blocked attempt remains visible with its guard outcome and the later browser route is selected successfully
- **AND** a DELETE blocked by the method guard never reaches the local fixture

#### Scenario: All remaining browser routes are blocked

- **WHEN** every remaining eligible browser attempt triggers a method or child-target guard within the shared budget
- **THEN** all blocked outcomes remain visible, no method or Operation is selected and discovery ends with no_match

### Requirement: Page POST requests during URL discovery

The browser attempt of `diagnose --url` SHALL allow page-initiated POST without address lists, opt-in flags or confirmation, while its initial request remains GET. Other method and child-target guards, refusal handling, cancellation, deadlines and progression SHALL remain unchanged. Other modes SHALL remain unchanged. Help, documentation and skill SHALL warn callers about repeated actions. Request and response content SHALL NOT be logged.

#### Scenario: Rendering requires a page POST

- **WHEN** a URL discovery browser page sends a POST to obtain the desired content
- **THEN** the POST reaches the source and the resulting rendered content can qualify the browser attempt
- **AND** no address list, flag or confirmation is required

#### Scenario: Explicit plans still block POST

- **WHEN** a browser page in `diagnose --plan` initiates a POST
- **THEN** the POST is blocked under the existing unsafe method behavior

#### Scenario: Other browser methods remain blocked

- **WHEN** a URL discovery page initiates a DELETE request
- **THEN** the request is blocked and the browser attempt fails under the existing guard behavior

#### Scenario: Discovery repeats an action

- **WHEN** more than one browser attempt executes a page action
- **THEN** the caller accepts the risk of repeated actions as documented in help, documentation and skill
