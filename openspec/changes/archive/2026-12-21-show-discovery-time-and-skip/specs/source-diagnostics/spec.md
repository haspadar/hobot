## ADDED Requirements

### Requirement: Active discovery time and solver attempts
Interactive discovery SHALL refresh active row elapsed time during waits without events. Solver rows SHALL show the actual one-based solver attempt and configured total, preserving a single elapsed timer across all retries and backoffs

#### Scenario: Silent solver retry
- **WHEN** a solver waits without progress events and subsequently retries
- **THEN** the active row timer continues to advance and the solver attempt changes from 1/3 to 2/3 when the next solver call starts

### Requirement: Skip the current discovery candidate
Interactive discovery SHALL provide a clickable Skip control and s shortcut while a candidate is active. Skip SHALL cancel only that candidate, including all pending solver retries and backoffs, record skipped without a replay operation, and continue to the next eligible candidate. Completed candidates SHALL remain unchanged. Global cancellation and budget expiry SHALL retain their existing meaning

#### Scenario: Skip solver backoff
- **WHEN** the operator clicks Skip or presses s during a solver call or backoff
- **THEN** that candidate ends as skipped without further retries and discovery proceeds

#### Scenario: Skip outside a candidate
- **WHEN** the operator presses s during preparation or after a candidate finishes
- **THEN** no candidate or global discovery context is cancelled

### Requirement: Persistent discovery results
Foreground discovery SHALL return automatically after completion or Ctrl+C. It SHALL retain a compact summary and at most one API operation for the current target. The last completed or interrupted interactive run SHALL replace a private report atomically at a stable path in the user cache. The report SHALL contain safe history and outcomes without curl commands. Normal output SHALL separate its location with a blank line and emphasize the Report label, or indicate a write failure

#### Scenario: Proxy takes precedence
- **WHEN** a direct HTTP request and a proxied headed Chromium request both match
- **THEN** only the proxied operation is recommended

#### Scenario: Least expensive successful method
- **WHEN** multiple current operations in the preferred route class succeed
- **THEN** prefer HTTP, TLS fingerprint, configured solvers in discovery order, then Chromium, preserving the first equal candidate

#### Scenario: Interrupted discovery
- **WHEN** the operator interrupts an active solver
- **THEN** retain earlier matching candidates and the interruption in the report without waiting for another key

#### Scenario: A match needs URL redaction
- **WHEN** no matching operation can be replayed because the tested URL was redacted
- **THEN** the terminal identifies a template with an invalid URL placeholder and the private report omits replay operations for redacted URLs

#### Scenario: No eligible operation
- **WHEN** every candidate failed, was skipped or was superseded
- **THEN** print the outcome and report path without a recommendation

#### Scenario: Copy the selected API operation
- **WHEN** an eligible match is printed after the terminal is restored
- **THEN** its JSON SHALL use two-space indentation and terminal syntax colors without line prefixes, remain selectable in scrollback, and contain no color escapes when NO_COLOR is set

## MODIFIED Requirements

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
- **THEN** the live tree shows proxy counts without aliases, header state and every started attempt with ordinal/eligible total, method, status/verdict and elapsed time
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
- **THEN** proxy counts and header state remain visible above completed numbered attempt rows and current activity, without aliases or header values in collapsed mode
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
- **THEN** its route aliases and addresses remain hidden, clipboard hints stay visible when space permits without a duplicate command row, and NO_COLOR suppresses color
- **AND** a narrow screen shows the status and a footer hint rather than a truncated command

#### Scenario: Local replay storage fails
- **WHEN** the legacy storage location is missing or unwritable
- **THEN** discovery does not access it and still offers safe JSON independently of legacy storage

### Requirement: Narrow terminal discovery report
At 24 columns the interactive report SHALL retain the HTTP status for each completed method. Method labels MAY be shortened, and ordinals and elapsed time MAY be omitted at narrow widths to preserve status and method. Safe JSON SHALL be available through explicit clipboard actions and expanded details while discovery runs. Resizing SHALL preserve native mouse, keyboard, layout and scrolling behavior.

#### Scenario: Resize completed report
- **WHEN** the live report with completed attempts is resized from a wide display to 24 columns
- **THEN** success and refusal HTTP statuses remain visible and the footer retains a stop hint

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
Live interactive discovery rows SHALL show aligned method and route columns. Methods SHALL distinguish HTTP, TLS profile, Solver and Chromium. Proxy numbers SHALL remain stable across stages and skipped routes. Expanded details SHALL explain transport and solver role.

#### Scenario: Mixed routes
- **WHEN** discovery tries plain, fingerprint, solver and browser stages
- **THEN** each started and completed row shows its method and route with stable proxy numbers
- **AND** expanding a proxy row reveals its alias and expanding a solver row explains its Cloudflare role

#### Scenario: Narrow terminal
- **WHEN** a terminal is resized to 24 columns
- **THEN** status and distinguishable method remain visible, with full route details on expansion
- **AND** wider terminals retain routes, elapsed time and copy hints as space permits
