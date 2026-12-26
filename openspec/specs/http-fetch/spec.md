# http-fetch Specification

## Purpose

Defines the synchronous fetch API contract and HTTP chain execution.

## Requirements

### Requirement: Synchronous fetch API

The service SHALL accept JSON through `POST /fetch` and return the result in the same HTTP call. The request specifies the target URL, method, and headers.

#### Scenario: The target server returned a refusal

- **WHEN** the target server returns HTTP 403
- **THEN** the API returns HTTP 200, preserves the target status in the `status` field, and returns the headers and body

#### Scenario: Service error

- **WHEN** the fetch cannot be performed or the operation is invalid
- **THEN** the API returns an appropriate 4xx or 5xx status and an `error` field

### Requirement: HTTP chain

The `plain` mode SHALL execute one to eight requests in the specified order. Requests within an operation SHALL share one cookie jar.

#### Scenario: The next request uses a cookie

- **WHEN** the first response stores a cookie for the target host and the next request falls within its scope
- **THEN** the next request sends the cookie and the operation result describes the final response

### Requirement: Extract values from HTTP JSON

The `plain` mode SHALL support named `json_value` results from the body of the final successful HTTP response.

#### Scenario: Document exceeds the ordinary body limit

- **WHEN** the final HTTP response contains 4 to 16 MiB of JSON and the client requests a small object and a separate field
- **THEN** the API returns both typed values in `results`

### Requirement: Reversible plain HTTP body encoding

A plain operation with a single result SHALL accept an optional `body_encoding` field set to `base64`. The final response SHALL contain padded standard base64 in `body` and the marker `body_encoding: "base64"`. The size limit SHALL apply to the source bytes before encoding. An unknown encoding, browser mode with encoding, or named results with encoding SHALL be rejected with HTTP 400.

#### Scenario: Binary response from a single request or chain

- **WHEN** a plain operation with a single result requests base64 and the final response contains invalid UTF-8 bytes
- **THEN** decoding `body` as standard base64 recovers every response byte, while the target status and headers are preserved

#### Scenario: Legacy response

- **WHEN** an operation omits `body_encoding` or sets it to an empty string
- **THEN** the JSON shape and body behavior remain unchanged, and the response omits `body_encoding`

#### Scenario: Empty body or target refusal

- **WHEN** an operation using base64 receives an empty body or an HTTP refusal from the target
- **THEN** the response still includes `body_encoding` and encodes the body, including an empty body

#### Scenario: Size limit

- **WHEN** the source body exceeds the server-configured plain/base64 limit (100 MiB by default)
- **THEN** the service rejects it before base64 encoding

#### Scenario: Invalid combination

- **WHEN** an operation specifies an unknown encoding or combines base64 with browser mode or named results
- **THEN** the service returns HTTP 400 before fetching

### Requirement: Server-owned binary source limit
The service SHALL default the final plain/base64 source-body limit to 104857600 bytes (100 MiB), configurable with a positive integer `serve --plain-base64-limit` and Compose `HOBOT_PLAIN_BASE64_LIMIT`. API callers SHALL NOT override it. Existing text, JSON and browser limits SHALL remain unchanged.

#### Scenario: Bounded decoded transport reads
- **WHEN** a response uses chunked transfer or automatic HTTP gzip decompression
- **THEN** reads SHALL consume at most the configured limit plus one decoded byte before encoding

#### Scenario: Cancelled operation
- **WHEN** an operation is cancelled while reading a body
- **THEN** it SHALL fail without returning partial base64

#### Scenario: Binary response above the old limit
- **WHEN** a plain/base64 final response contains more than 4 MiB but no more than the configured server limit
- **THEN** decoding its base64 body SHALL recover the original bytes

#### Scenario: Oversized binary response
- **WHEN** the decoded transport body exceeds the configured limit
- **THEN** the service SHALL return an error without a partial body or encoding marker

### Requirement: Operator-configured proxy routing

The service SHALL accept named endpoints and named round-robin pools from a server-side configuration file. A plain operation SHALL be able to select a configured endpoint or pool by name. The chosen endpoint SHALL remain fixed across the operation, including redirects and eligible retries. An explicit empty proxy string or an empty inventory SHALL preserve the native transport behavior.

#### Scenario: Concurrent operations use separate exits

- **WHEN** two simultaneous operations select a pool with two endpoints and the concurrency limits admit both
- **THEN** the service dispatches the operations through different endpoints without changing the route of either in flight

#### Scenario: Unknown route

- **WHEN** a caller supplies a name absent from the configuration
- **THEN** the service returns HTTP 400 before dispatch

### Requirement: Configurable operation concurrency

The service SHALL allow an operator to set the maximum number of simultaneous operations in the configuration file and override it with a command-line option. Exhaustion SHALL return HTTP 503. Existing per-host limits SHALL continue to apply.

#### Scenario: The flag overrides the file

- **WHEN** the file sets the concurrency to one and the flag sets it to two
- **THEN** the global limit admits two simultaneous operations

### Requirement: Optional upstream inactivity limit
Plain operations SHALL accept an integer idle_timeout_ms from 0 to 300000. Zero or omission SHALL disable it without changing existing behavior. Positive values SHALL limit each upstream exchange independently of the overall timeout_ms. Browser operations SHALL reject positive values.

#### Scenario: Silent upstream
- **WHEN** an exchange does not deliver complete response headers, or makes no body read progress, within the idle interval
- **THEN** it SHALL fail with an upstream idle timeout classified as service HTTP 504, distinct from cancellation and the overall deadline

#### Scenario: Active long transfer
- **WHEN** body reads continue to deliver bytes within each idle interval
- **THEN** a transfer longer than idle_timeout_ms SHALL succeed unless the overall deadline, cancellation or another limit intervenes

#### Scenario: Headers and gzip observation
- **WHEN** idle control is enabled
- **THEN** header timing SHALL run from RoundTrip entry until complete final response headers, without claiming per-byte header accuracy, and automatic gzip body progress SHALL be observed before decompression

#### Scenario: Operation scope
- **WHEN** an operation redirects, follows a chain or qualifies for the existing single retry
- **THEN** each exchange SHALL have its own idle interval while retaining the same operation deadline and selected proxy, without extending retry eligibility or timing admission or solver work

### Requirement: Browser TLS fingerprint for plain fetch

Plain operations SHALL accept an optional `tls_fingerprint` naming a browser profile from the tls-client catalog. When set, the plain transport SHALL emulate that browser's TLS ClientHello (JA3/JA4) and HTTP/2 fingerprint instead of Go's defaults; omission or empty string SHALL preserve the current transport. Browser mode, unknown profiles and `retry_policy.read_only_post` SHALL be rejected with HTTP 400.

#### Scenario: Fingerprint selects the browser handshake

- **WHEN** a plain operation sets a known `tls_fingerprint` (for example `chrome_154`, `firefox_148`, `safari_27_2`)
- **THEN** the outgoing TLS handshake and HTTP/2 frames follow the selected browser profile rather than Go's defaults, while cookie handling, redirects, retries, size limits and JSON extraction remain unchanged

#### Scenario: Fingerprint with a Cloudflare pass

- **WHEN** a plain operation sets a known `tls_fingerprint` together with `cloudflare: true`
- **THEN** the service earns the FlareSolverr pass and fetches with the browser TLS fingerprint, applying the pass cookie and User-Agent

#### Scenario: Unknown profile

- **WHEN** a caller sets a `tls_fingerprint` that is not in the catalog
- **THEN** the service returns HTTP 400 before dispatch

#### Scenario: Browser mode

- **WHEN** a caller sets `tls_fingerprint` on a browser operation
- **THEN** the service returns HTTP 400 before dispatch

#### Scenario: Read-only POST replay protection is preserved

- **WHEN** a caller combines `tls_fingerprint` with `retry_policy.read_only_post`
- **THEN** the service returns HTTP 400 before dispatch, because the fingerprint transport cannot guarantee the fresh HTTP/1 connections that read-only POST replay relies on

### Requirement: Explicit delay before a plain operation
Plain operations SHALL accept delay_before_ms as an integer from 0 to 30000 inclusive. Omission and zero SHALL retain existing behavior. Null, other JSON types, out-of-range values and positive browser delays SHALL be rejected with HTTP 400. Direct CLI GET SHALL accept --delay-before-ms with the same range

#### Scenario: First request and ordered chain
- **WHEN** a caller supplies a positive delay for a plain operation
- **THEN** the service SHALL wait once before the first request, including the first operation of a client, without adding waits between entries of requests or redirect hops

#### Scenario: Cancellation and budgets
- **WHEN** the context is cancelled or the overall operation deadline expires during the pause
- **THEN** the operation SHALL stop without contacting the source, acquiring a host lease or consuming an attempt, and the pause SHALL NOT extend the overall deadline or consume an attempt timeout

#### Scenario: Retries
- **WHEN** a delayed operation qualifies for legacy or explicit retries
- **THEN** the delay SHALL be paid once outside the retry loop and existing retry eligibility, backoff, server pacing and route selection SHALL remain unchanged

#### Scenario: Independent callers
- **WHEN** delayed operations execute concurrently
- **THEN** their waits SHALL be independent and SHALL NOT reserve host capacity or mutate shared pacing or circuit state; global operation capacity SHALL still apply, and callers needing serial spacing SHALL serialize operations themselves

### Requirement: Incomplete HTTP refusal body
Plain operations SHALL preserve upstream 400..599 status and headers after body-reading premature EOF or connection reset. The API SHALL return HTTP 200, empty body and body_error with code incomplete_body and a diagnostic message. Partial bytes, body_encoding and named results SHALL NOT be returned. Chains SHALL stop at that response. Existing explicit retry selections and service errors for other failure classes SHALL remain unchanged.

#### Scenario: Truncated terminal refusal
- **WHEN** a local origin returns 403 with Content-Length 100 and closes after seven bytes
- **THEN** the API returns status 403 with body_error.code incomplete_body and empty body, with one upstream request under default retries

#### Scenario: Truncated successful response
- **WHEN** a 2xx response body ends prematurely
- **THEN** the API returns a service error without partial bytes

#### Scenario: Unchanged complete response and other failures
- **WHEN** responses are complete or the operation fails through cancellation, deadlines, idle timeouts or output limits
- **THEN** existing response and service-error contracts remain unchanged

#### Scenario: Explicit retry selection
- **WHEN** a caller selects a retryable 5xx and its transport error in retry_policy
- **THEN** the internal body-reading error remains available to the bounded existing retry policy

#### Scenario: Interrupted chain
- **WHEN** an intermediate 4xx/5xx body ends prematurely
- **THEN** subsequent HTTP requests are not sent, and no partial bytes are extracted or encoded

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

### Requirement: Repeatable operation preparation
Preparing an operation SHALL produce one ordered execution request list without changing input request fields. Validation, JSON serialization, diagnostic export and replay SHALL remain repeatable and preserve explicit idle zero, retry false and empty retry error selections. Existing request-versus-requests validation SHALL remain unchanged.

#### Scenario: Prepare and serialize twice
- **WHEN** a single request or request chain is validated, prepared and serialized repeatedly
- **THEN** the input remains unchanged and each roundtrip preserves its accepted wire form and retry behavior

#### Scenario: Explicit zero and empty selection
- **WHEN** an operation explicitly disables idle timeout, legacy retries or retryable errors
- **THEN** export and replay preserve these selections rather than restoring defaults

### Requirement: Decode HTML extraction source
Plain html_value extraction SHALL decode HTML using standard HTTP charset, BOM and meta detection before HTML parsing. Raw and base64 responses SHALL retain their existing byte behavior. Decoded HTML SHALL obey the existing HTML source bound.

#### Scenario: Legacy page
- **WHEN** a loopback response declares ISO-8859-1 in HTTP or meta
- **THEN** extracted text preserves accented characters

### Requirement: Ordered XML text arrays
Plain named xml_value SHALL require xml_schema with a root-relative path of local element names and an optional namespace URI applying to every path component. It SHALL return selected descendant text in document order as an array, without whitespace normalization or URL loading. No match SHALL return an empty array. Optional text_prefix SHALL filter complete texts by a literal case-sensitive prefix before output; oversize output SHALL fail without truncation.

#### Scenario: Compressed sitemap
- **WHEN** a successful response contains a gzip file with a default-namespace sitemap larger than 4 MiB
- **THEN** explicit loc selection returns ordered texts within the existing 16 MiB structured source and 4 MiB named-output bounds

### Requirement: Bounded inert XML
XML extraction SHALL bound decoded source to 16 MiB, depth to 256, tokens to 1000000, path to 32 elements and encoded output to the existing named-result limit. It SHALL observe cancellation, reject directives including DTD, malformed XML and unknown entities, and never resolve external resources. Gzip-file decoding SHALL validate its checksum and apply the decoded source limit.

#### Scenario: Hostile input
- **WHEN** XML includes a DTD or gzip expands beyond the source limit
- **THEN** extraction fails without partial results

### Requirement: Bounded raw text matches
Plain named regex_matches SHALL return all complete non-overlapping RE2 matches over charset-decoded source text in source order. Patterns SHALL be nonempty and at most 1024 bytes, sources at most 16 MiB after charset decoding, matches at most 10000, and encoded named output at most 4 MiB. Excess SHALL fail atomically. No match SHALL return an empty array. Match results SHALL NOT trigger URL requests.

#### Scenario: Inert carriers
- **WHEN** a caller matches image-like strings in markup, scripts and comments
- **THEN** all matches are returned in source order without executing scripts

### Requirement: Explicit XML text trimming
Optional xml_schema.trim_space SHALL default to false. When true it SHALL trim surrounding Unicode whitespace before text_prefix filtering and returning a text value.

#### Scenario: Formatted location
- **WHEN** a selected text surrounds its URL with newlines and spaces and trim_space is true
- **THEN** the trimmed value is filtered by its literal prefix and returned without surrounding whitespace

### Requirement: Unambiguous XML namespaces
XML extraction SHALL accept an optional UTF-8 BOM only at the start of decoded source. It SHALL reject duplicate lexical or expanded attribute names, undeclared namespace prefixes and invalid reserved namespace declarations.

#### Scenario: Encoded gzip file
- **WHEN** HTTP gzip content encoding wraps a gzip file containing BOM-prefixed XML
- **THEN** both independent gzip layers are decoded and selected texts are returned

#### Scenario: Namespace ambiguity
- **WHEN** two attribute prefixes resolve to the same expanded name or an element prefix is undeclared
- **THEN** extraction fails without partial results

### Requirement: Bounded RE2 search work
Before searching, the extractor SHALL reject patterns compiling to more than 4096 RE2 instructions or a cost of (decoded source bytes + 1) multiplied by compiled instruction count exceeding 16777216. It SHALL reject anchors, word boundaries and patterns capable of empty matches.

#### Scenario: Costly repeat
- **WHEN** a caller supplies [ab]{1000}c against 65536 ASCII a bytes
- **THEN** extraction rejects the compiled work cost before running the search

### Requirement: Cumulative cancellable RE2 work
The extractor SHALL charge every rune read, including lookahead, EOF and repeated suffix reads, times the instruction count against a shared 16777216-unit budget. It SHALL check cancellation on every read and after search, without background goroutines. Reader errors SHALL fail atomically even if the engine returns a provisional match.

#### Scenario: Repeated suffix work
- **WHEN** a caller supplies a*z|a against 8192 ASCII a bytes
- **THEN** the cumulative search budget fails atomically

### Requirement: Text subtree exclusion
Optional exclude CSS selectors SHALL apply to text as well as spaced_text, omitting matching descendant subtrees inside the selected node while preserving text concatenation and existing whitespace normalization. Defaults SHALL remain unchanged. stop_before SHALL remain restricted to spaced_text.

#### Scenario: Excluded inline chrome
- **WHEN** text selects a p containing foo, a span.x containing drop, and b containing bar, with exclude .x
- **THEN** the result is foobar

### Requirement: Optional named JSON values
Named json_value selections SHALL accept boolean optional, default false. Only absent object members and out-of-range canonical array indices SHALL yield null when true. Invalid source JSON, duplicate keys, invalid pointer syntax, noncanonical array indices and traversal through scalars SHALL remain errors. Other selection types SHALL reject optional, including false. Existing bounds and atomic failures SHALL remain unchanged in both transports.

#### Scenario: Alternative response fields
- **WHEN** one response contains data but no errors and both named pointers are optional
- **THEN** data is returned and errors is null without another request or a response body copy

#### Scenario: Strict default
- **WHEN** a missing pointer omits optional or sets it false
- **THEN** extraction fails without partial values

### Requirement: Selected embedded HTML text
Named json_value and HTML json_script SHALL accept html_text_paths relative to the selected value, with RFC6901 tokens and * for array elements only. Missing paths and null SHALL remain unchanged; non-null leaves SHALL be strings and incompatible traversal SHALL fail. HTML SHALL be inertly parsed using spaced_text semantics. Other JSON fields and numeric precision SHALL be preserved.

#### Scenario: Nested descriptions
- **WHEN** selected JSON contains HTML strings in a profile and review array and html_text_paths selects only those leaves
- **THEN** only those strings become spaced text and missing/null fields remain unchanged

### Requirement: Embedded HTML transformation budgets
Paths SHALL be bounded to 16 unique entries, 1024 bytes and 32 tokens each. Each transformation SHALL bound traversal to 100000 visits, 1024 strings, aggregate HTML to 4 MiB, 50000 DOM nodes and 2000000 HTML work units. Existing HTML depth, cancellation and output bounds SHALL remain effective.

#### Scenario: Oversized transformation
- **WHEN** selected fragments exceed a cumulative budget
- **THEN** extraction fails atomically without partial named values

### Requirement: Automatic allocation of free proxies

When proxy is omitted and endpoints exist, POST /fetch SHALL reserve the next free compatible endpoint in round-robin order by sorted alias across the service. Identical endpoint URLs SHALL share a slot. The selector SHALL skip automatic, named or pooled operations in flight and exclude endpoints with URL credentials for browser mode. It SHALL release reservations on all exit paths.

#### Scenario: Explicit selection remains independent
- **WHEN** a caller supplies a proxy or pool name
- **THEN** normal named selection and concurrency rules still apply and automatic allocation observes the endpoint as busy until all users finish

#### Scenario: Rotate across free endpoints
- **WHEN** three sequential operations omit proxy with two free endpoints
- **THEN** the service selects the first, the second and the first endpoint

#### Scenario: No free compatible endpoint
- **WHEN** all configured compatible endpoints are occupied or none support the requested transport
- **THEN** automatic routing returns HTTP 503 without dispatching a request or falling back to an unconfigured route

#### Scenario: Release on cancellation
- **WHEN** an in-flight operation is cancelled and its fetch returns
- **THEN** the released endpoint is eligible for subsequent operations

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
