## ADDED Requirements

### Requirement: Synchronous HTTP discovery endpoint
The service SHALL accept POST /discover with one strict JSON object containing required safe http(s) url, optional transport equal to http (the default), optional integer proxy_limit from 0 through 256, and optional nonempty string contains and matches predicates. Predicates SHALL use CLI substring and Go regexp semantics with AND. Unknown, duplicate, null, malformed and extra JSON values SHALL fail before I/O without echoing supplied values.

#### Scenario: Service-owned route selection
- **WHEN** proxy_limit is omitted
- **THEN** discovery inherits diagnose.proxy_limit from the service profile and its direct_last setting
- **AND** an absent effective limit selects direct only, zero selects all responsive distinct proxies, and positive limits bound the selected proxy count

#### Scenario: Completed discovery
- **WHEN** all selected HTTP candidates complete
- **THEN** the response contains only proxies (an array of successful aliases) and direct (a boolean)
- **AND** superseded attempts do not count and a completed run with no matching responses returns an empty array and false

#### Scenario: Infrastructure or interruption failure
- **WHEN** capture, shared admission, all route transports, budget or cancellation prevents completion
- **THEN** the service returns a sanitized error with a non-success HTTP status; budget, cancellation and shared admission failures remain errors even after an earlier match
- **AND** upstream refusal, non-2xx, empty content and predicate mismatches remain completed nonmatches

#### Scenario: Shared service resources
- **WHEN** discovery overlaps another service operation
- **THEN** operation capacity, Chromium capacity, host admission and proxy occupancy remain shared with fetch
- **AND** diagnostic deadlines extend the response write deadline to cover the configured budget

#### Scenario: Diagnostic implementation reuse
- **WHEN** a valid discovery request runs
- **THEN** it uses existing plain diagnostics, safe header capture, content checks, confirmed redirects and redaction under service defaults, budget and cancellation
- **AND** it does not read external profiles, invoke a CLI, write report files, prepare solvers or navigate browser candidates

#### Scenario: An individual proxy fails
- **WHEN** a selected proxy fails but another current route completes its source exchange
- **THEN** discovery skips the failed route and preserves the other route results, as the CLI does
