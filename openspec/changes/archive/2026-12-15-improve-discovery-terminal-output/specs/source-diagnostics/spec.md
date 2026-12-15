## MODIFIED Requirements

### Requirement: Live discovery output

Discovery SHALL use compact colored interactive text with proxy counts, header state, aligned per-attempt verdicts and in-place live activity. It SHALL preserve `-v`, `-vv`, JSON, redirected formats, requests, budgets and exit status. NO_COLOR SHALL disable color. Reports SHALL hide secrets. Interactive completion SHALL exit without waiting and list local replay commands for safe matching HTTP 200 variants.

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
- **AND** normal completion and Ctrl+C restore the original terminal modes without waiting for input
- **AND** redirected stdin is never read

#### Scenario: Eligible total changes

- **WHEN** a selected proxy becomes unavailable during an attempt
- **THEN** unsupported methods and remaining attempts through the unavailable route are excluded from the displayed total

### Requirement: Ordered discovery verdicts

Discovery SHALL retain every started attempt in order with method, safe route, source status and stable outcome. Full text and JSON SHALL include a safe Operation and serve curl command for each replayable success. Compact interactive output SHALL use local replay commands. Reports SHALL hide raw errors, bodies, cookies, secrets and URL parameters. Redacted URLs and solver-owned references SHALL have no commands. Budget, cancellation and unsafe stops SHALL remain nonzero after success.

#### Scenario: Multiple successes

- **WHEN** plain and browser succeed
- **THEN** both attempts and their individual replay commands are retained

#### Scenario: First request succeeds

- **WHEN** plain returns matching non-empty 2xx content
- **THEN** the successful plain attempt is recorded and all eligible later methods still run

#### Scenario: Failed attempts remain visible

- **WHEN** earlier methods return empty content, mismatched content, another source status, error, refusal or timeout before a successful method
- **THEN** their individual safe outcomes remain visible before the successful entry

#### Scenario: Stopped methods are not failures

- **WHEN** budget or cancellation stops the run
- **THEN** only started methods appear and the final stopping reason is retained

## ADDED Requirements

### Requirement: Private local replay records

Interactive discovery SHALL atomically save safe replayable matching HTTP 200 Operations in a private user directory and print `hobot fetch --replay <id>` with the method. IDs SHALL be unpredictable and strictly validated. Private regular-file records SHALL exclude secrets and hidden URLs, expire after seven days and be cleaned on subsequent writes. Replay SHALL execute the saved Operation locally and output its body without requiring a service. Ordinary fetch SHALL retain its behavior.

#### Scenario: Replay a matching method

- **WHEN** an operator runs a displayed replay command
- **THEN** fetch uses the stored method, route, headers and request options and prints the response body without substituting a direct GET
- **AND** named routes come from the trusted diagnostic configuration

#### Scenario: Bind the original solver

- **WHEN** a Cloudflare result is saved
- **THEN** the original named solver identity and an endpoint digest are retained without storing its endpoint
- **AND** a missing/changed solver or unnamed one-off override cannot silently fall back to another solver

#### Scenario: Unsafe or stale record

- **WHEN** a replay ID is invalid, missing, expired or names an insecure file
- **THEN** fetch fails before network activity with an actionable safe error

#### Scenario: Storage failure

- **WHEN** local storage fails for one or more successful variants
- **THEN** identical failure reasons are reported once while other successful replay commands remain available

#### Scenario: Hidden URL or mismatch

- **WHEN** an attempt has a redacted URL, a mismatch or a solver-owned reference
- **THEN** no replay record or local replay command is created

#### Scenario: Agent output

- **WHEN** discovery uses --json
- **THEN** no replay record is written and the report retains its existing self-contained Operation and curl command
