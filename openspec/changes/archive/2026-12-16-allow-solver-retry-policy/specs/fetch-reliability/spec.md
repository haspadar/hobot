## ADDED Requirements

### Requirement: Named solver retry policy composition
Eligible plain requests SHALL accept a named solver with retry_policy, including bodyless GET/HEAD and opted-in read-only POST. Retries SHALL execute ordinary plain requests with the selected solver pass and preserve existing pass caching and invalidation. Legacy cloudflare SHALL remain ineligible, browser solver requests SHALL remain rejected, and all existing retry policy bounds and replay restrictions SHALL apply.

#### Scenario: Retry a transient response with cached clearance
- **WHEN** a named solver supplies a pass and the plain request returns a selected 503 followed by 200
- **THEN** the service SHALL retry the plain request using the cached cookies and user agent without another solver call

#### Scenario: Preserve validation boundaries
- **WHEN** a policy is combined with legacy cloudflare, browser solver, unsafe writes or invalid policy fields
- **THEN** the service SHALL reject the operation before upstream I/O
