## MODIFIED Requirements

### Requirement: Live discovery output

Discovery text SHALL offer a concise default with one transient progress row in interactive terminals, `-v` attempt progress and `-vv` full safe details in terminals and files. Verbosity SHALL preserve requests, budgets, exit status, JSON and rejection of removed plan flags. Refusals SHALL be distinguishable from connection failures without color. NO_COLOR SHALL disable color. JSON and redirected output SHALL have no terminal controls or live updates.

#### Scenario: Default concise result

- **WHEN** discovery finishes without a verbosity flag
- **THEN** text shows the count of configured distinct proxy candidates (zero in direct-only mode) and matching methods or the stop reason without aliases, headers, attempts or commands, including when redirected

#### Scenario: Attempt progress

- **WHEN** discovery runs with `-v`
- **THEN** text reports each started attempt and its outcome and ends with the concise result without header values or replay commands

#### Scenario: Full safe details

- **WHEN** discovery runs with `-vv`
- **THEN** text retains full safe attempt details, proxy aliases, captured headers and replay commands without exposing bodies, cookies or URL query values

#### Scenario: JSON with verbosity

- **WHEN** discovery runs with `--json` and any verbosity flag
- **THEN** it emits only the unchanged structured report with no terminal controls or text progress

#### Scenario: Interrupted run after a match

- **WHEN** a method matched but discovery later stops on budget, cancellation or an unsafe method
- **THEN** concise text identifies the match and the stop reason and the command still returns nonzero

#### Scenario: An attempt takes time

- **WHEN** an interactive discovery attempt takes time and `-v` or `-vv` is enabled
- **THEN** the CLI shows the active method, safe route, phase and elapsed time, then the outcome without relying on color
- **AND** redirected default text and JSON do not show live updates

#### Scenario: Default interactive progress

- **WHEN** discovery runs without verbosity or JSON in an interactive terminal
- **THEN** one rewritten row shows the current proxy check with candidate count, header capture or numbered attempt with method, and elapsed time, without proxy aliases, header values or stage blocks
- **AND** every update fits strictly inside the current terminal width, including after resizing
- **AND** completion, failure and cancellation clear the row before the unchanged concise result

