## ADDED Requirements

### Requirement: Explicit endpoint sets
POST /fetch SHALL accept an optional nonempty `proxies` array of unique configured endpoint aliases. Initial rotation and ordinary 403 recovery SHALL use only these endpoints with shared occupancy and browser compatibility, without direct fallback. Omitted selectors SHALL retain existing behavior.

#### Scenario: Invalid or conflicting selectors
- **WHEN** aliases are empty, unknown, pools, duplicate names or duplicate endpoint URLs, or new fields are null or mistyped
- **THEN** the service SHALL reject the operation before I/O
- **AND** `proxy` including an explicit empty string, `proxies` and active `discover` SHALL be mutually exclusive, while discovery false SHALL be inactive

#### Scenario: Selected endpoint rotation
- **WHEN** a caller supplies two endpoint aliases and the first returns ordinary 403
- **THEN** existing eligible forbidden recovery may use the other endpoint within the original retry budget and never an endpoint outside the list

### Requirement: Safe cached HTTP discovery for fetch
POST /fetch SHALL accept `discover:true` or an object containing optional positive Go-duration `ttl` (default one hour), `contains` and `matches` checks. Active discovery SHALL require one bodyless plain GET with a diagnostic-safe URL (reject malformed query encoding and credential names including auth and key before I/O) and invoke the shared HTTP /discover implementation.

#### Scenario: Restricted diagnostic execution
- **WHEN** fetch discovery selects endpoint candidates
- **THEN** it SHALL force `proxy_limit=0` and `direct_last=false` independently of the profile
- **AND** diagnostic requests SHALL NOT receive caller credentials or headers, execute unsafe operations, invoke solvers or fetch through direct
- **AND** the subsequent selected fetch SHALL retain its original operation contract with captured identity defaults

#### Scenario: Host cache across paths
- **WHEN** paths on the same origin use the same discovery conditions and TTL
- **THEN** they share a bounded in-memory cache until expiry, eviction or exhaustion; other schemes, ports or conditions remain isolated

#### Scenario: Shared cold diagnostics
- **WHEN** concurrent callers need the same cold entry
- **THEN** they share one fill, each may cancel its wait, and the last cancelled waiter stops the fill; diagnostics have the configured diagnose budget followed by the normal fetch budget while the client deadline bounds both

#### Scenario: No matching endpoint
- **WHEN** completed diagnostics find no matching endpoints
- **THEN** the service returns an explicit service error without direct fallback

#### Scenario: Forbidden route exclusion
- **WHEN** a selected route returns 403, including the final response with no remaining retries
- **THEN** that route is excluded from that cache generation until refresh, an old response cannot invalidate a newer generation, and an exhausted entry may refresh on the next request without replaying beyond retry limits

#### Scenario: Occupied endpoints
- **WHEN** matching endpoints are temporarily busy
- **THEN** the service reports capacity without treating occupancy as cache exhaustion, and diagnostics and fetch retain shared proxy occupancy, host admission and one operation slot

### Requirement: Preserve diagnostic HTTP identity
Cached fetch discovery SHALL retain only captured `User-Agent`, `Accept` and `Accept-Language` headers with each cache generation and apply them as defaults to the selected GET on cold and warm cache hits. Explicit caller header names SHALL override these defaults case-insensitively. Header merging SHALL NOT mutate caller maps. Caller headers and credentials SHALL NOT enter diagnostics or cached defaults. Header storage SHALL count toward cache memory bounds.

#### Scenario: Source requires captured identity
- **WHEN** diagnostics succeed only with a captured User-Agent and the caller omits it
- **THEN** both the initial selected GET and later cached GETs SHALL use that captured identity, including through credentialed configured proxies

#### Scenario: Explicit identity and caller isolation
- **WHEN** a caller supplies a differently cased User-Agent or private headers
- **THEN** that explicit identity SHALL take precedence for its fetch, without modifying cached defaults or forwarding private values during diagnostics

### Requirement: Delay precedes diagnostic source contact
Active fetch discovery SHALL apply `delay_before_ms` once before diagnostics or the selected GET contacts the source. Delay SHALL consume the normal fetch budget, diagnostics SHALL use their independent budget, and the selected fetch SHALL receive only the remaining normal budget. Explicit overall deadlines and cancellation SHALL bound all phases. Existing operations without active discovery SHALL remain unchanged.

#### Scenario: Delay exceeds the fetch budget
- **WHEN** delay_before_ms cannot complete within timeout_ms
- **THEN** the operation SHALL time out before diagnostics or any source request
