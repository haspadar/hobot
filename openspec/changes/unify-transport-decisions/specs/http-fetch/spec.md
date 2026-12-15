## ADDED Requirements

### Requirement: Transport capability preflight
The service SHALL reject requested unavailable solver or browser capabilities before upstream I/O, including fingerprint routes. Executor assembly SHALL be separate from the HTTP adapter.

#### Scenario: Solver is disabled
- **WHEN** any request in a chain requests Cloudflare clearance without a configured solver
- **THEN** the service SHALL return HTTP 400 without fetching any request in the chain

### Requirement: Safe transport failures
CLI fetch and HTTP service failures SHALL omit request URLs, query values, credentials and arbitrary remote service text while retaining stable useful failure reasons. Internal wrapped errors SHALL preserve identity and type.

#### Scenario: Solver returns private text
- **WHEN** a solver fails with arbitrary diagnostic text
- **THEN** public error output SHALL contain a stable solver reason without that text

### Requirement: Bounded single solver document
The solver client SHALL require exactly one JSON document within its response size limit, permitting only trailing whitespace and requiring actual EOF.

#### Scenario: Extra solver response data
- **WHEN** a valid response is followed by another document, junk or bytes beyond the limit
- **THEN** the response SHALL be rejected

### Requirement: Bounded clearance lifecycle
The clearance cache SHALL bound completed entries by capacity and idle lifetime and SHALL bound independent unfinished cold solves. Concurrent waiters for a host SHALL share a solve; caller cancellation SHALL stop only its own wait.

#### Scenario: Capacity reached
- **WHEN** a new cold host arrives while all solve slots are occupied
- **THEN** the operation SHALL fail with a stable capacity error without starting additional work

### Requirement: Distinct replay policies on shared response facts
Retry and refusal consumers SHALL share status and header presence facts while preserving mode-specific replay permissions. Any Cf-Mitigated presence SHALL prevent retry. Any Retry-After presence SHALL prevent ordinary retry except explicit 429 and opted-in 5xx handling, which SHALL retain their strict parsing rules.

#### Scenario: Incomplete legacy refusal
- **WHEN** a legacy plain safe read receives HTTP 403 then an idle timeout during the body without terminal headers
- **THEN** the existing single retry SHALL remain eligible, while an explicit policy SHALL treat that unselected status as terminal

### Requirement: Compressed progress on supported plain transports
Both standard and fingerprint transports SHALL observe compressed progress before automatic gzip decompression when idle control is enabled. Explicit Accept-Encoding, Range and HEAD semantics SHALL be preserved.

#### Scenario: Compressed stream remains active
- **WHEN** compressed bytes arrive inside every idle interval without producing decoded bytes
- **THEN** both supported transports SHALL keep the exchange active
