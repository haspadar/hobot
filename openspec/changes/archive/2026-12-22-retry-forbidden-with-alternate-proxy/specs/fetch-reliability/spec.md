## ADDED Requirements

### Requirement: Bounded alternate exit for ordinary forbidden reads
The /fetch service SHALL accept serve.forbidden_retries as an integer from 0 through 9, default 2 additional retries.

#### Scenario: Another endpoint succeeds
- **WHEN** an automatically routed safe GET receives ordinary 403 and a free unused compatible endpoint exists
- **THEN** it retries through that endpoint and returns its response

#### Scenario: No further endpoint
- **WHEN** all allowed endpoint URLs have already been used or are busy
- **THEN** the last 403 status, headers and body are returned without another request

#### Scenario: Client owns retry policy
- **WHEN** retry is false or retry_policy is supplied
- **THEN** no alternate forbidden retry occurs

#### Scenario: Preserve bounded execution
- **WHEN** this requirement applies
- **THEN** Zero SHALL disable forbidden retries. A single bodyless plain GET/HEAD or initial browser GET MAY retry ordinary 403 before steps and extraction, within the original operation deadline. Explicit retry:false, any retry_policy, solver selection, legacy Cloudflare, request chains, writes, challenges and Cf-Mitigated SHALL exclude this behavior. Every additional attempt SHALL reserve a free compatible endpoint with a previously unused URL from automatic selection or the original named pool. Explicit endpoint and direct routes SHALL remain pinned. No direct fallback SHALL occur. Admission, pacing, cancellation and concurrency SHALL remain enforced. Exhausted alternatives SHALL return the last 403 unchanged.

## MODIFIED Requirements


#### Scenario: Metadata-only browser byte refusals
- **WHEN** browser base64 receives 403 without challenge headers
- **THEN** recovery requires a known bounded Content-Length and bounded streamed classification without recognized challenge markers; unknown, oversized, malformed or unreadable bodies prevent replay and returned refusal data remains metadata-only
- **AND** an allowed alternative is reserved before classification and released if classification or cancellation prevents replay


#### Scenario: Encoded plain refusal challenges
- **WHEN** a plain base64 refusal contains a recognized challenge after decoding
- **THEN** it SHALL NOT retry; malformed or decoded refusal bodies larger than 4 MiB SHALL also remain terminal

### Requirement: Bounded retries preserve operation ownership
Explicit retry policies SHALL retain one route and overall retry budget.

#### Scenario: Pinned route
- **WHEN** a policy retries a redirected read through a proxy pool
- **THEN** every hop and attempt uses the same selected proxy and shared host policies

#### Scenario: Terminal HTTP response
- **WHEN** all configured attempts return HTTP 500
- **THEN** the service returns the final upstream response and performs no additional attempt

#### Scenario: Preserve bounded execution
- **WHEN** this requirement applies
- **THEN** Default ordinary 403 retries MAY switch to an unused allowed endpoint as specified by Bounded alternate exit for ordinary forbidden reads. Foreign hosts SHALL remain terminal unless redirect_hosts allows all actual hosts; that opt-in SHALL pace every HTTP hop. Otherwise existing pacing SHALL apply. Cancellation, deadline expiry and Cf-Mitigated SHALL remain terminal; 403 SHALL remain terminal for explicit retry policies; Retry-After on non-429 SHALL prevent retry unless retry_after_5xx explicitly enables a selected 5xx on a safe plain read. Exhaustion SHALL return the last outcome without an extra attempt.

### Requirement: Server policy ownership and isolation
One immutable process configuration SHALL control all host circuits. State SHALL remain isolated by host and selected route, while host pacing, concurrency, retry eligibility, response contracts, recovery probes and outcome classification SHALL remain unchanged. The configured cooldown SHALL control both idle streak expiry and open-circuit recovery. Logical donor phase budgets SHALL remain the caller's orchestration responsibility

#### Scenario: Terminal ordinary refusal
- **WHEN** an admitted operation receives ordinary HTTP 403 after temporary failures
- **THEN** its circuit streak SHALL reset; default ordinary 403 recovery MAY continue on an unused allowed endpoint

#### Scenario: Shared safety protection
- **WHEN** another caller reaches the shared host-and-route threshold
- **THEN** a subsequent operation SHALL obey that circuit regardless of its caller's donor phase budget
