## MODIFIED Requirements

### Requirement: Live discovery output

Discovery SHALL use a tview TreeView for default foreground interactive stdin and stdout terminals, except TERM=dumb. Proxies, Headers, Attempts and each attempt SHALL expand independently with visible ▶/▼ markers. Mouse clicks, wheel, arrows and Enter SHALL use standard widget input; d SHALL toggle details compatibly. Updates and resize SHALL preserve existing expansion and focus. Completed reports SHALL remain interactive until q/Esc with an explicit hint and available replay commands; --auto-exit SHALL skip that wait. Ctrl+C SHALL cancel active work and restore the terminal without waiting. After exit the result and the same replay commands SHALL remain in scrollback. Replay records SHALL be prepared once. Diagnostic execution SHALL publish events through a narrow observer and SHALL NOT branch on presentation mode; presentation SHALL receive only safe display data. Existing network safety and request behavior SHALL remain unchanged.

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
- **THEN** it prepares local replay records once, shows their commands in the completed tree and prints the same commands after terminal restoration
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

