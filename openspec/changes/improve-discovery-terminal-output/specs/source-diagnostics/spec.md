## MODIFIED Requirements

### Requirement: Live discovery output

Discovery SHALL show a compact colored default in interactive terminals with persistent proxy counts without aliases, header capture state and an aligned single-line result for every started attempt. Results SHALL include the ordinal, eligible attempt total, method, source status and verdict and elapsed time. Only eligible candidates SHALL count, including after a route becomes unavailable. Current activity SHALL update in place and fit resized terminals. `d` SHALL expand or collapse safe details in place with a visible hint. Completion SHALL exit without waiting and cancellation SHALL restore terminal state. Redirected stdin SHALL NOT be read. NO_COLOR SHALL disable color. `-v` and `-vv` SHALL remain supported. JSON and redirected output SHALL retain their existing control-free formats. Presentation SHALL NOT change requests, budgets or exit status. Default interactive completion SHALL list safe local `hobot fetch --replay <id>` commands for matching HTTP 200 attempts; mismatched HTTP 200 responses SHALL remain distinct and have no command.

#### Scenario: Operator watches the run

- **WHEN** discovery runs in an interactive terminal without verbosity flags
- **THEN** proxy and header stages remain visible followed by each started attempt with a bounded live current row
- **AND** HTTP 403, matched HTTP 200, HTTP 429 and timeout have distinct readable verdicts without depending on color

#### Scenario: Details and terminal ownership

- **WHEN** stdin and stdout are interactive terminals and the operator presses `d` during discovery
- **THEN** safe details toggle in place and the hint reflects their state
- **AND** discovery restores terminal modes on normal completion and Ctrl+C without consuming redirected stdin

#### Scenario: Eligible total changes

- **WHEN** a selected proxy becomes unavailable during an attempt
- **THEN** unsupported methods and remaining attempts through the unavailable route are excluded from the displayed total

#### Scenario: Existing automation

- **WHEN** output is redirected or `--json` is selected
- **THEN** the existing text or structured report is preserved without terminal controls or keyboard capture

#### Scenario: Safe command list

- **WHEN** a matching HTTP 200 attempt has a replay command
- **THEN** interactive completion prints its local `hobot fetch --replay <id>` command for copying
- **AND** mismatched, redacted and solver-owned attempts do not acquire commands

### Requirement: Ordered discovery verdicts

Discovery SHALL retain every started attempt in order with method, safe route, source status and stable outcome. Full text and JSON reports SHALL include a safe Operation and runnable serve curl command for each successful replayable attempt; compact interactive presentation and local replay commands SHALL follow the Live discovery output and Private local replay records requirements. Reports SHALL hide raw errors, bodies, cookies, secrets and URL parameters. Commands SHALL be omitted for redacted URLs and solver-owned references. Budget, cancellation and unsafe stops SHALL remain nonzero even after success.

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

Interactive human discovery SHALL atomically save only safe replayable matching HTTP 200 Operations in a private user directory and print `hobot fetch --replay <id>` with the method. IDs SHALL be unpredictable and strictly validated. Records SHALL exclude secrets and redacted URLs, be private regular files, expire after seven days and be cleaned on subsequent writes. Storage failures and missing, unsafe, invalid or expired records SHALL produce actionable safe errors. `fetch --replay` SHALL execute the saved Operation locally using trusted diagnostic routes and solver configuration, preserving the successful variant and outputting its body. Named solver identity and an endpoint digest SHALL bind Cloudflare replay to the successful solver without storing its endpoint; a missing/changed solver or unnamed one-off override SHALL NOT fall back to another solver. It SHALL NOT silently substitute a direct GET or require a service. Ordinary fetch SHALL retain its behavior. JSON discovery SHALL retain self-contained Operation and curl fields and SHALL NOT create local replay records.

#### Scenario: Replay a matching method

- **WHEN** an operator runs a displayed replay command
- **THEN** fetch uses the stored method, route, headers and request options and prints the response body

#### Scenario: Unsafe or stale record

- **WHEN** a replay ID is invalid, missing, expired or names an insecure file
- **THEN** fetch fails before network activity with a safe error

#### Scenario: Agent output

- **WHEN** discovery uses --json
- **THEN** no replay record is written and the report retains its existing Operation and command
