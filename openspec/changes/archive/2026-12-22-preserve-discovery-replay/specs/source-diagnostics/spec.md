## MODIFIED Requirements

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
- **AND** the final JSON SHALL equal the selected safe API operation or its redacted template, retaining the proxy alias, captured headers, timeout, retry and method settings when present, without exposing proxy endpoints or credentials
- **AND** the private report SHALL keep the full safe tested operation or a separate operation_template with an invalid URL placeholder for a redacted match
- **AND** machine output and per-attempt copy actions SHALL remain unchanged
