# fetch-reliability Specification

## Purpose

Defines load admission, retries for transient failures, and request protection for unavailable hosts.

## Requirements

### Requirement: Shared capacity per host
HTTP and Chromium SHALL share a configurable positive per-host operation capacity, default 20, and a 250ms admission interval. serve --host-concurrency SHALL configure it. Without redirect_hosts, only initial request hosts SHALL reserve slots; browser subresources remain outside admission. Allowlisted plain retries SHALL additionally admit every actual redirect host. Browser capacity and route circuit breakers SHALL remain.

#### Scenario: Host is at capacity
- **WHEN** a host has exhausted its configured capacity
- **THEN** the service immediately returns HTTP 503 with error while another host retains its independent capacity

#### Scenario: Startup configuration
- **WHEN** an operator sets --host-concurrency
- **THEN** only a positive integer is accepted and shared by HTTP and Chromium

### Requirement: Bounded HTTP retry

When `retry_policy` is absent, the service SHALL allow one retry of a single bodyless HTTP GET or HEAD after a transient network error or a 502, 503, or 504 response. The retry SHALL respect the operation’s overall deadline.

#### Scenario: Operation contains a write or browser actions

- **WHEN** an HTTP chain, POST request, or browser scenario fails
- **THEN** the service returns the result of the first attempt

#### Scenario: Original response contains Retry-After

- **WHEN** the target response for an operation without `retry_policy` contains `Retry-After` or `Cf-Mitigated`
- **THEN** the service returns it without retrying

### Requirement: Circuit breaker
The service SHALL block new operations for a host and selected route after the configured threshold of consecutive eligible final temporary failures, default three, for the configured cooldown, default 30s. Counting SHALL remain after retries for single requests without browser steps. Cooldown SHALL also control quiet-period expiry and idle pruning. Outcome classes, responses, pacing, capacity and route isolation SHALL remain unchanged

#### Scenario: Recovery probe
- **WHEN** the configured protective pause expires
- **THEN** the service admits one recovery probe and uses its outcome to update the circuit

#### Scenario: Recovery across multiple hosts
- **WHEN** a probing chain visits multiple recovering hosts
- **THEN** each host is updated from its last attributable outcome in that chain

#### Scenario: Another route remains available
- **WHEN** a configured proxy opens a circuit for a host
- **THEN** other routes retain independent circuits under shared host concurrency and pacing

### Requirement: Per-operation plain retry control
The service SHALL accept an optional top-level boolean `retry` in plain operations. Omission and true SHALL preserve existing retry eligibility; false SHALL skip only the additional retryFetcher attempt. Explicit null and non-booleans SHALL be rejected. Browser operations SHALL reject any explicit retry option. Plain chains SHALL accept the option without gaining retry eligibility. No automatic retry after Refusal, proxy switching, solver changes, or admission policy changes SHALL be introduced.

#### Scenario: Delayed upstream 503 with retries disabled
- **WHEN** a single plain bodyless GET receives a delayed upstream 503 with retry false
- **THEN** exactly one upstream attempt occurs and API HTTP 200 preserves upstream status 503 and the selected response format

#### Scenario: Existing default policy
- **WHEN** the same eligible request omits retry or sets it true
- **THEN** the existing maximum of two attempts and all existing eligibility exclusions remain in effect

#### Scenario: Invalid mode or type
- **WHEN** retry is null or non-boolean, or explicitly provided in browser mode
- **THEN** validation returns API HTTP 400 before dispatch

### Requirement: Explicit plain retry policy
The service SHALL accept `retry_policy` with `attempts` from 1 through 10, `backoff_ms` from 1 through 30000, and `max_backoff_ms` from `backoff_ms` through 30000 (default 30000). `statuses` SHALL contain unique codes from 500 through 599 or 429, defaulting to [502,503,504]; [] SHALL leave only transient transport failures eligible. Existing behavior for omitted `retry`, `retry: true`, and `retry: false` SHALL be preserved.

#### Scenario: Explicit opt-in
- **WHEN** a single bodyless GET/HEAD without Cloudflare receives 429 and `statuses` explicitly contains 429
- **THEN** the service may retry the request within the total attempt limit

#### Scenario: Recover on the third attempt
- **WHEN** a single GET has attempts 3, backoff_ms 500, max_backoff_ms 30000 and statuses [500], and the upstream returns 500, 500, 200
- **THEN** the service makes exactly three calls with minimum delays 500ms and 1000ms and returns the final 200 response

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

### Requirement: Explicit independent deadlines
The service SHALL preserve timeout_ms as the overall 1..300000ms budget with its existing default. With a policy, overall_timeout_ms MAY select 1..1800000ms, mutually exclusive with explicit timeout_ms. attempt_timeout_ms MAY cap each attempt to 1..300000ms. Overall includes admission, backoff and attempts; idle_timeout_ms retains exchange scope. The HTTP response deadline SHALL support the chosen overall budget plus response margin.

#### Scenario: Full client retry budget
- **WHEN** a client sets overall_timeout_ms 361500, attempt_timeout_ms 120000, idle_timeout_ms 30000 and three attempts with 500ms initial backoff
- **THEN** validation accepts the full budget without a silent cap at 300000ms

### Requirement: Strict retry input validation
The service SHALL reject explicit retry with retry_policy, duplicate or unknown fields, null or mistyped policy/budget fields, and zero budget fields. New budgets SHALL require a policy. Policies SHALL require either plain mode with one bodyless GET/HEAD or an explicitly guaranteed read-only POST without Cloudflare, or browser mode with one bodyless GET request without Cloudflare. Browser policy execution SHALL be limited to initial navigation, never the whole scenario.

#### Scenario: Unsafe or conflicting operation
- **WHEN** a caller supplies a policy on POST without the read_only_post guarantee, a request chain, browser HEAD, or combines retry with retry_policy
- **THEN** the service rejects the operation before contacting the upstream

#### Scenario: Browser initial GET policy
- **WHEN** a browser operation supplies a policy on its initial bodyless GET
- **THEN** validation accepts it and all replay remains within initial navigation

### Requirement: Explicit rate limit waiting
For an explicitly selected 429, the service SHALL wait for the greater of the backoff and `Retry-After` (integer seconds or HTTP-date), without shortening the server-requested pause. A wait exceeding 30 seconds or the overall deadline SHALL return the original 429. If the header is absent, the pause SHALL be at least one second; an invalid, empty, or ambiguous header SHALL prevent retry. Cancellation SHALL interrupt the wait; `attempt_timeout_ms` SHALL bound the attempt itself.

#### Scenario: Valid pause
- **WHEN** one operation receives 429 with `Retry-After: 1`, followed by 200
- **THEN** the second request occurs no earlier than one second later and returns 200

#### Scenario: Wait cannot be honored
- **WHEN** `Retry-After` is invalid, exceeds 30 seconds, or exceeds the remaining deadline
- **THEN** the service returns the original 429 status, headers, and body without retry

### Requirement: Explicit allowlisted redirect retries
A plain retry policy MAY set redirect_hosts to a nonempty unique list of exact hostnames including the initial host. URL, port, wildcard, null and malformed entries SHALL be rejected. This option SHALL require one bodyless GET/HEAD without Cloudflare. Omission SHALL retain existing behavior. Redirects outside the list or with invalid HTTP(S) URLs SHALL NOT be contacted.

#### Scenario: Recover after an allowed redirect
- **WHEN** a single safe read redirects between allowlisted hosts and ends with selected 503 or opted-in 429 followed by 200
- **THEN** the original safe chain may retry within one attempt count and overall deadline, with unchanged path/query and proxy route

#### Scenario: Terminal refusal
- **WHEN** any redirect response or final response has Cf-Mitigated, or the final response is 403
- **THEN** no further redirect or retry occurs

### Requirement: Actual host admission for opt-in redirects
Every actual host SHALL use shared capacity, pacing and circuit policy for the selected route. Leases SHALL be reused per host and retained until operation completion, with nonblocking acquisition and release on cancellation. Unvisited allowlist entries SHALL NOT reserve slots. Each actual host SHALL receive only its own last upstream outcome.

#### Scenario: Opposite concurrent chains
- **WHEN** A to B and B to A run concurrently with capacity one per host
- **THEN** saturated admission fails immediately without cyclic waiting and all leases are released

#### Scenario: A chain revisits its source
- **WHEN** A redirects to B and then to A with capacity one
- **THEN** the operation reuses its A lease without double acquisition and respects host pacing

### Requirement: Origin credentials isolation across retry chains
Allowlisted retry chains SHALL strip caller headers and Host overrides at origin changes and partition cookies by origin across attempts. No credential SHALL be forwarded to another host, scheme or port. Retry-After rules, output limits, total deadlines and explicit status selection SHALL retain their existing bounds.

#### Scenario: Domain cookie and sensitive headers
- **WHEN** an origin sets a parent-domain cookie or receives caller Authorization, Cookie or custom secret headers before redirecting to a sibling host or another port
- **THEN** the other origin receives none of those credentials, while its own cookies survive later attempts

### Requirement: Explicit read-only POST guarantee
A retry_policy MAY set read_only_post true only for one plain POST without Cloudflare or redirect_hosts. Default SHALL be false. The caller SHALL guarantee absence of side effects and safety of identical replay even after an ambiguous lost response. Body and supplied headers SHALL be preserved. Cross-origin redirects SHALL stop before forwarding. Chains and other writes SHALL remain ineligible

#### Scenario: Explicit read-only search
- **WHEN** a caller guarantees read-only POST and selects a recoverable failure
- **THEN** Hobot replays the original request within the existing attempts, delay, route and overall budget

### Requirement: Selectable failure classes
retry_policy.errors MAY contain unique transport and timeout strings. Empty SHALL disable error retries. Omission SHALL preserve legacy plain GET/HEAD errors and SHALL enable no error retries for POST or browser. statuses SHALL retain its existing defaults and constraints. Cancellation, overall expiry, 401/403, challenge and unsafe navigation SHALL be terminal

#### Scenario: Ambiguous POST completion
- **WHEN** an opted-in read-only POST loses its response
- **THEN** it retries only if the corresponding errors class is explicitly selected

### Requirement: Initial browser failure safety
Explicit browser error retries SHALL occur only before document response, redirect or commit and before steps/extraction. Only known temporary Chromium transport failures or pre-response navigation timeouts SHALL qualify. A timed-out navigation SHALL be stopped before retry. Browser cancellation SHALL interrupt navigation, stopping and delays. Existing status retry behavior SHALL remain

#### Scenario: Failed initial GET recovers
- **WHEN** a selected temporary failure occurs before any document response
- **THEN** initial GET may repeat and steps and extraction execute once after success

#### Scenario: Unsafe or late failure
- **WHEN** a redirect, response, commit, aborted navigation, TLS failure or scenario/extraction failure occurs
- **THEN** browser error retry does not replay the navigation or scenario

### Requirement: Bounded configurable server failure guard
The server SHALL retain a shared host-and-selected-route safety circuit, configurable through serve.host_failure_threshold from 1 to 100 and serve.host_failure_cooldown from 1ms to 30m. Shipped defaults SHALL remain three and 30s. Flags SHALL override file settings. Zero or disabling settings SHALL be rejected

#### Scenario: Explicit five-failure guard
- **WHEN** the server threshold is five and five consecutive eligible operations fail
- **THEN** all five SHALL retain their upstream results and the next operation SHALL fail before upstream I/O during cooldown

#### Scenario: Compatible default admission
- **WHEN** the caller omits configuration overrides
- **THEN** the fourth operation after three eligible failures SHALL be rejected during the existing 30s cooldown

### Requirement: Server policy ownership and isolation
One immutable process configuration SHALL control all host circuits. State SHALL remain isolated by host and selected route, while host pacing, concurrency, retry eligibility, response contracts, recovery probes and outcome classification SHALL remain unchanged. The configured cooldown SHALL control both idle streak expiry and open-circuit recovery. Logical donor phase budgets SHALL remain the caller's orchestration responsibility

#### Scenario: Terminal ordinary refusal
- **WHEN** an admitted operation receives ordinary HTTP 403 after temporary failures
- **THEN** its circuit streak SHALL reset; default ordinary 403 recovery MAY continue on an unused allowed endpoint

#### Scenario: Shared safety protection
- **WHEN** another caller reaches the shared host-and-route threshold
- **THEN** a subsequent operation SHALL obey that circuit regardless of its caller's donor phase budget

### Requirement: Explicit safe-read Retry-After on 5xx
A retry_policy MAY set retry_after_5xx to a boolean, default false. True SHALL require one bodyless plain GET/HEAD without Cloudflare and MAY combine with redirect_hosts. Only selected 500..599 responses with no body error or Cf-Mitigated header SHALL become eligible through this option. Existing defaults, methods, terminal refusals, challenge and redirect restrictions SHALL remain unchanged.

#### Scenario: Allowed redirect recovers
- **WHEN** a single safe read follows an allowed redirect to selected 503 with Retry-After 1, then succeeds
- **THEN** the original operation SHALL repeat within its existing attempts and overall deadline using the same route, waiting at least one second and exponential backoff

#### Scenario: Invalid or unaffordable server pause
- **WHEN** Retry-After is empty, malformed, repeated, exceeds 30 seconds or cannot fit the remaining overall deadline
- **THEN** the original upstream status, headers and body SHALL be returned without retry

#### Scenario: Valid bounded pause
- **WHEN** a selected 5xx supplies exactly one nonnegative integer seconds or HTTP-date Retry-After value within 30 seconds
- **THEN** the retry SHALL wait at least the greater of that pause and exponential backoff without shortening the pause to max_backoff_ms, and cancellation SHALL interrupt waiting

#### Scenario: Default and unsupported operations
- **WHEN** retry_after_5xx is omitted or false, or true is supplied for POST or browser
- **THEN** omitted and false SHALL preserve current behavior and unsupported operations SHALL be rejected before dispatch

### Requirement: Named solver retry policy composition
Eligible plain requests SHALL accept a named solver with retry_policy, including bodyless GET/HEAD and opted-in read-only POST. Retries SHALL execute ordinary plain requests with the selected solver pass and preserve existing pass caching and invalidation. Legacy cloudflare SHALL remain ineligible, browser solver requests SHALL remain rejected, and all existing retry policy bounds and replay restrictions SHALL apply.

#### Scenario: Retry a transient response with cached clearance
- **WHEN** a named solver supplies a pass and the plain request returns a selected 503 followed by 200
- **THEN** the service SHALL retry the plain request using the cached cookies and user agent without another solver call

#### Scenario: Preserve validation boundaries
- **WHEN** a policy is combined with legacy cloudflare, browser solver, unsafe writes or invalid policy fields
- **THEN** the service SHALL reject the operation before upstream I/O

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

#### Scenario: Metadata-only browser byte refusals
- **WHEN** browser base64 receives 403 without challenge headers
- **THEN** recovery requires a known bounded Content-Length and bounded streamed classification without recognized challenge markers; unknown, oversized, malformed or unreadable bodies prevent replay and returned refusal data remains metadata-only
- **AND** an allowed alternative is reserved before classification and released if classification or cancellation prevents replay

#### Scenario: Encoded plain refusal challenges
- **WHEN** a plain base64 refusal contains a recognized challenge after decoding
- **THEN** it SHALL NOT retry; malformed or decoded refusal bodies larger than 4 MiB SHALL also remain terminal

### Requirement: Per-operation forbidden retry budget
POST /fetch SHALL accept optional forbidden_retries as an integer from 0 through 9 counting additional ordinary 403 retries. Omission or null SHALL preserve serve.forbidden_retries; zero SHALL disable recovery for that operation. The override SHALL NOT change service defaults or any existing eligibility, endpoint, exclusion, concurrency or deadline rule.

#### Scenario: Explicit operation budget
- **WHEN** an eligible operation supplies forbidden_retries 4 and enough free unused allowed endpoints exist
- **THEN** it SHALL make at most five ordinary forbidden attempts within the original deadline

#### Scenario: Preserve service budget
- **WHEN** forbidden_retries is omitted or null
- **THEN** the configured service budget SHALL apply

#### Scenario: Invalid budget
- **WHEN** forbidden_retries is outside 0..9 or is not an integer or null
- **THEN** the operation SHALL be rejected before upstream I/O
