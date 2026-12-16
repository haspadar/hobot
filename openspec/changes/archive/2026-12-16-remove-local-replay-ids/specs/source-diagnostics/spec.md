## REMOVED Requirements

### Requirement: Private local replay records

**Reason**: Self-contained service requests replace local IDs
**Migration**: Use hobot discover --json or -vv and HTTP /fetch; existing records remain untouched

### Requirement: Immediate attempt-bound replay commands

**Reason**: One attempt row replaces duplicate numbered commands
**Migration**: Select an eligible attempt and press c or j

## MODIFIED Requirements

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
- **THEN** it shows one numbered row per attempt with method, verdict and elapsed time; eligible matching HTTP 200 attempts offer c curl and j JSON actions without local persistence; terminal exit prints a compact summary and --json/-vv guidance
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
- **THEN** safe details expand or collapse in place with a visible hint
- **AND** completion exits after q/Esc or --auto-exit and Ctrl+C restores the original terminal modes without waiting for input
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
- **THEN** discovery does not access it and still offers safe JSON and curl without a storage warning

### Requirement: Narrow terminal discovery report
At 24 columns the interactive report SHALL retain the HTTP status for each completed method. Method labels MAY be shortened, and ordinals and elapsed time MAY be omitted at narrow widths to preserve status and method. Safe curl and JSON SHALL be available through explicit clipboard actions, expanded details, --json or -vv with a visible hint. Resizing SHALL preserve native mouse, keyboard, layout and scrolling behavior.

#### Scenario: Resize completed report
- **WHEN** the report is resized from a wide display to 24 columns
- **THEN** success and refusal HTTP statuses remain visible and the report explains how to obtain safe curl and JSON

### Requirement: Explicit diagnostic browser mode
Discovery and header capture SHALL default to headless Chromium without a display or visible window. --headed SHALL explicitly select headed mode for both stages. Headers and page JavaScript SHALL preserve the real browser identity. Serve configuration SHALL remain independent.

#### Scenario: Default discovery without a display
- **WHEN** discovery runs without --headed
- **THEN** header capture and browser attempts use headless Chromium without requiring Xvfb or modifying the captured User-Agent


#### Scenario: Replay mode compatibility
- **WHEN** an operator submits a discovered browser Operation to the service
- **THEN** the service uses its own browser settings and does not consult legacy local records

## ADDED Requirements

### Requirement: Explicit safe clipboard actions

Interactive discovery SHALL copy the selected eligible matching HTTP 200 attempt command only on c and its compact JSON Operation only on j using the terminal clipboard API. Both SHALL come from the same safe exported Operation used by JSON and verbose reports. Redacted URLs and unsafe or hidden data SHALL NOT be copyable. Expanded details SHALL wrap escaped curl and pretty JSON without truncation. NO_COLOR and native selection SHALL remain supported.

#### Scenario: Copy a successful attempt
- **WHEN** an operator selects a safe matching HTTP 200 attempt and presses c or j
- **THEN** the clipboard receives its actual service curl or Operation JSON respectively without creating a local record

#### Scenario: Resizing while inspecting an attempt
- **WHEN** the selected detail line is rewrapped after a width change
- **THEN** the same attempt remains selected and its copy actions still target that attempt

#### Scenario: No implicit clipboard writes
- **WHEN** discovery updates, resizes, expands or exits
- **THEN** it does not write the clipboard
