## MODIFIED Requirements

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
Foreground discovery SHALL return automatically after completion or Ctrl+C, retaining safe proxy and header summaries, all started attempt rows, a compact summary and at most one API operation for the current target in scrollback. Each run SHALL atomically replace a private report at a short, stable per-user path in temporary storage

#### Scenario: Report location
- **WHEN** an interactive run completes or is interrupted
- **THEN** save safe history and outcomes without curl commands and print the path after a blank line with an emphasized Report label, or indicate a write failure

#### Scenario: Unavailable report path
- **WHEN** another user has reserved the short filename in shared temporary storage
- **THEN** try a stable user-specific fallback and display the actual saved path

#### Scenario: Proxy takes precedence
- **WHEN** a direct HTTP request and a proxied headed Chromium request both match
- **THEN** only the proxied operation is recommended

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
