## ADDED Requirements

### Requirement: Immediate attempt-bound replay commands
Interactive discovery SHALL save each eligible matching HTTP 200 replay once on attempt completion and show its numbered command immediately below that attempt. Resize and exit SHALL reuse its ID. After exit, one line per command SHALL retain the complete command and an aligned shell comment with original attempt ordinal and method. Existing output policies, redaction and expiry SHALL remain enforced.

#### Scenario: An early method matches
- **WHEN** attempt 2 returns matching HTTP 200 and later attempts are running
- **THEN** command 2 is already visible below attempt 2 and its ID stays unchanged after resize and exit

#### Scenario: A method cannot be replayed
- **WHEN** an attempt is mismatched, non-200, redacted, unsafe or a solver-owned reference
- **THEN** it does not gain a local replay command and repeated identical storage failures are reported once

### Requirement: Explicit diagnostic browser mode
Discovery and header capture SHALL default to headless Chromium without a display or visible window. --headed SHALL explicitly select headed mode for both stages. Replay SHALL retain the actual selected mode, including legacy headed records. Headers and page JavaScript SHALL preserve the real browser identity. Serve configuration SHALL remain independent.

#### Scenario: Default discovery without a display
- **WHEN** discovery runs without --headed
- **THEN** header capture and browser attempts use headless Chromium without requiring Xvfb or modifying the captured User-Agent

#### Scenario: Replay mode compatibility
- **WHEN** a new browser replay is saved
- **THEN** it records headless or headed explicitly and executes that same mode
- **AND** existing version 1 records still execute headed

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
- **THEN** discovery SHALL intercept and abort a Chromium navigation in the selected mode (headless by default, headed with --headed) before the first source request and reuse its User-Agent and any available Accept and Accept-Language values on plain and fingerprint attempts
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


### Requirement: Live discovery output

Default foreground interactive discovery SHALL use a tview TreeView on tcell, preserving output safety, requests and exit status. It SHALL retain independent expansion and focus across updates, support mouse and keyboard navigation and retain completed reports until q/Esc or --auto-exit. Automated output SHALL NOT wait for input. Ctrl+C and terminal loss SHALL release terminal resources.

#### Scenario: Inspect stages during and after discovery

- **WHEN** an operator clicks Proxies, Headers, Attempts or an attempt during work or after completion
- **THEN** only that block toggles, visible markers update and subsequent progress preserves selection and expansion
- **AND** wheel, arrows, Enter and resize remain available until q/Esc closes the finished report

#### Scenario: Automation and cancellation

- **WHEN** discovery uses --json, -v, -vv, redirected stdin or stdout, background execution or TERM=dumb
- **THEN** it SHALL NOT start the tree or wait for input and SHALL preserve output and exit status
- **AND** --auto-exit SHALL finish an interactive run without waiting, Ctrl+C SHALL cancel work, terminal modes SHALL be restored and NO_COLOR SHALL disable color

#### Scenario: Safe completed commands

- **WHEN** discovery completes with safe matching HTTP 200 variants
- **THEN** it has prepared each local replay record once on attempt completion, shows its numbered command immediately below that attempt during work and afterwards, and prints the same numbered commands after terminal restoration without a separate Commands branch
- **AND** bodies, cookies, credentials, query strings and terminal or widget markup injection SHALL NOT appear in display data

#### Scenario: Default concise result

- **WHEN** discovery finishes without a verbosity flag
- **THEN** interactive text retains proxy counts without aliases, header state and every started attempt with ordinal/eligible total, method, status/verdict and elapsed time
- **AND** redirected text retains the existing concise proxy count, matching methods and stop reason without attempts or commands

#### Scenario: Attempt progress

- **WHEN** discovery runs with `-v`
- **THEN** text reports each started attempt and its outcome and ends with the concise result without header values or replay commands

#### Scenario: Full safe details

- **WHEN** discovery runs with `-vv`
- **THEN** text retains full safe attempt details, proxy aliases, captured headers and serve curl commands without exposing bodies, cookies or URL query values

#### Scenario: JSON with verbosity

- **WHEN** discovery runs with `--json` and any verbosity flag
- **THEN** it emits only the unchanged structured report with no terminal controls, text progress or local replay records

#### Scenario: Interrupted run after a match

- **WHEN** a method matched but discovery later stops on budget, cancellation or an unsafe method
- **THEN** text identifies the match and the stop reason and the command still returns nonzero

#### Scenario: An attempt takes time

- **WHEN** an interactive discovery attempt takes time
- **THEN** the CLI updates the current method and elapsed time in place, showing safe route and phase with expanded details or verbosity
- **AND** redirected text and JSON do not show live updates or terminal controls

#### Scenario: Default interactive progress

- **WHEN** discovery runs without verbosity or JSON in an interactive terminal
- **THEN** proxy counts and header state remain visible above completed numbered attempt rows and current activity, without aliases or header values in collapsed mode
- **AND** every update fits strictly inside the current terminal width after resizing
- **AND** completion, failure and cancellation restore the previous screen and cursor and print the permanent report

#### Scenario: Operator reads a verdict

- **WHEN** attempts return HTTP 403, matched HTTP 200, HTTP 429 or timeout
- **THEN** their rows show distinct readable Forbidden, Matched, Rate limit and Timeout verdicts without depending on color
- **AND** mismatched HTTP 200 responses show Mismatch and never acquire a replay command

#### Scenario: Details and terminal ownership

- **WHEN** stdin and stdout are interactive terminals and the operator presses `d` during discovery
- **THEN** safe details expand or collapse in place with a visible hint
- **AND** completion exits after q/Esc or --auto-exit and Ctrl+C restores the original terminal modes without waiting for input
- **AND** redirected stdin is never read

#### Scenario: Eligible total changes

- **WHEN** a selected proxy becomes unavailable during an attempt
- **THEN** unsupported methods and remaining attempts through the unavailable route are excluded from the displayed total

#### Scenario: Presentation boundary

- **WHEN** diagnostic execution publishes progress
- **THEN** it uses typed events through a narrow observer without presentation-mode branches
- **AND** a focused presentation package receives safe display data without operations, bodies, cookies or secret headers



#### Scenario: Commands do not expose collapsed details
- **WHEN** an attempt is collapsed
- **THEN** its route aliases and addresses remain hidden, the command stays visible without a duplicate Commands branch, and NO_COLOR suppresses color
- **AND** a narrow screen shows the original ordinal and an exit hint rather than a truncated command

#### Scenario: Local replay storage fails
- **WHEN** saving a successful variant fails
- **THEN** a safe warning is visible immediately in the active report and identical reasons are reported only once
