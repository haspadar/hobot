# browser-fetch Specification

## Purpose

Defines Chromium scenario execution, result selection, and operation isolation.

## Requirements

### Requirement: Chromium scenario

The `browser` mode SHALL accept one initial GET, execute the supplied actions in request order, and return HTML, selected text, or a captured network response.

#### Scenario: A click triggers an AJAX request

- **WHEN** a click action declares the expected response method and URL
- **THEN** the response waiter is registered before the click and stores the matching response under the specified name

### Requirement: Operation isolation

The service SHALL reuse a Chromium process with a separate browser context for each operation. By default, one browser scenario may run at a time. The service SHALL accept a positive `browser_concurrency` value from configuration and allow `--browser-concurrency` to override it. The global and per-host limits SHALL continue to apply.

#### Scenario: Chromium is busy

- **WHEN** the number of running browser scenarios reaches the limit
- **THEN** the service reports that capacity is busy with HTTP 503

### Requirement: Named browser operation results

A browser operation SHALL accept a `results` object instead of `result` and return values under the names supplied by the client.

#### Scenario: Page HTML and an AJAX value

- **WHEN** a scenario requests HTML and a JSON value from a named response captured after a click
- **THEN** the API returns the HTML and the original typed JSON value in one `results` object

#### Scenario: JSON path is missing

- **WHEN** a syntactically valid JSON Pointer does not identify a value in the captured response
- **THEN** the API returns an error containing the result name and no partial `results` object

### Requirement: Extract JSON from an element

The `browser` mode SHALL support a named `json_value` result using a CSS selector for a text source containing JSON and a JSON Pointer to the selected value.

#### Scenario: Embedded page data

- **WHEN** a scenario identifies an element whose text content contains JSON and provides a path within that JSON
- **THEN** the API returns the selected typed value under the result name

### Requirement: Browser extraction limit

The browser SHALL check the size of extracted HTML, visible text, and embedded JSON before transferring the string over CDP.

#### Scenario: Result exceeds the limit

- **WHEN** an extracted string exceeds the byte limit
- **THEN** Chromium returns an over-limit indication and the service returns a size error

### Requirement: Consistent browser User-Agent

A browser operation with a supplied User-Agent SHALL apply it to network requests and navigator.userAgent within that operation. The override SHALL NOT leak into subsequent operations. The supported browser request headers SHALL remain Accept, Accept-Language and User-Agent.

#### Scenario: Explicit User-Agent

- **WHEN** a caller supplies User-Agent to a browser operation
- **THEN** the initial navigation, page fetch requests and navigator.userAgent use that value

#### Scenario: Next operation has no override

- **WHEN** another operation omits User-Agent on the reused Chromium process
- **THEN** it uses the browser default identity

#### Scenario: Sensitive extra header

- **WHEN** a browser operation supplies Cookie, Authorization or another unsupported header
- **THEN** the API rejects the operation before navigation

#### Scenario: Explicitly empty User-Agent

- **WHEN** a caller supplies an empty User-Agent
- **THEN** Chromium uses its default User-Agent consistently for HTTP and navigator.userAgent

#### Scenario: Case-insensitive duplicate browser header

- **WHEN** two browser header keys differ only in letter case
- **THEN** the API rejects the operation before navigation

### Requirement: Browser proxy routes
A browser operation SHALL be able to select a configured endpoint or pool with `proxy`. Each isolated browser context SHALL use its chosen endpoint for navigation, redirects and subresources. Default ordinary 403 recovery MAY create a fresh context on an unused allowed endpoint before any actions. Routes requiring URL credentials SHALL be rejected for browser operations.

#### Scenario: Concurrent operations in one Chromium process

- **WHEN** two simultaneous browser operations select a pool with two endpoints and the browser and operation limits admit both
- **THEN** separate browser contexts in the shared process use their respective endpoints simultaneously

### Requirement: Opt-in initial navigation retries
Browser operations SHALL accept retry_policy with unchanged bounds and defaults for completed initial GET responses before steps only. A missing policy SHALL preserve one navigation except for bounded default ordinary 403 retries through unused allowed endpoints. Navigation errors and timeouts SHALL remain terminal. Successful navigation SHALL permanently end replay eligibility.

#### Scenario: Recover before actions
- **WHEN** a safe initial URL returns 503 then 200 under an explicit policy permitting 503
- **THEN** two initial navigations occur and the scenario runs exactly once after success

#### Scenario: Successful navigation ends replay eligibility
- **WHEN** a click, later navigation, captured response or extraction fails after successful initial navigation
- **THEN** neither initial navigation nor any step is replayed

#### Scenario: Terminal response or exhausted budget
- **WHEN** the initial response is 403, contains Cf-Mitigated, belongs to a different host, is not selected, or exhausts attempts
- **THEN** its status, headers and HTML return without running steps or additional attempts

#### Scenario: Waiting is bounded
- **WHEN** an explicitly selected 429 requests a valid Retry-After
- **THEN** the existing maximum of exponential backoff and server pause applies without shortening the pause, within the shared overall deadline and fixed wait ceiling

#### Scenario: Navigation timeout
- **WHEN** attempt_timeout_ms expires during initial navigation
- **THEN** the operation fails without another navigation or scenario actions

### Requirement: Browser retry resource ownership
Explicit retry policies SHALL use the same browser context, proxy and host lease for all attempts and steps.

#### Scenario: Navigation-only attempt timer
- **WHEN** initial navigation succeeds within attempt_timeout_ms and steps take longer than that timer
- **THEN** steps continue under the overall deadline without another navigation

#### Scenario: History changes during retry fallback
- **WHEN** a fragment retry returns no HTTP response and a hashchange handler replaces the current path before fallback reload
- **THEN** the operation fails without reloading that path, for both load and domcontentloaded readiness

#### Scenario: Preserve bounded execution
- **WHEN** this requirement applies
- **THEN** Default ordinary 403 retries MAY use fresh contexts and route leases, preserving the overall deadline. Each additional navigation SHALL pass the shared host pacer. attempt_timeout_ms SHALL cap each navigation attempt, not steps or extraction. A same-document retry fallback SHALL verify the requested URL and initiate reload atomically with respect to page history changes; a changed URL SHALL fail without contacting the changed route.

### Requirement: Initial navigation readiness
Browser Operation SHALL accept wait_until with values load and domcontentloaded. Omission SHALL retain load. Other values and use outside browser mode SHALL be rejected. The option SHALL select only the initial GET navigation readiness and SHALL NOT alter step or extraction semantics.

#### Scenario: Hanging subresource
- **WHEN** a main document reaches DOMContentLoaded with a hanging image and wait_until is domcontentloaded
- **THEN** the operation proceeds to steps/extraction and returns the actual document status, headers and current HTML without waiting for load

#### Scenario: Compatible load default
- **WHEN** wait_until is omitted or load
- **THEN** initial navigation retains its existing load readiness

#### Scenario: Redirect and response attribution
- **WHEN** an initial navigation redirects or a later step navigates
- **THEN** readiness belongs to the initial main document loader, and results preserve the existing initial/final document status and header attribution

#### Scenario: Bounded navigation without scenario replay
- **WHEN** attempt_timeout_ms, the overall deadline or cancellation ends navigation or a later step fails
- **THEN** existing timeout and retry_policy safety applies, post-response failures are terminal, and no scenario action is replayed

#### Scenario: Terminal refusals
- **WHEN** the initial response is 401, 403 or has Cf-Mitigated
- **THEN** its status and headers remain terminal and no scenario action runs

#### Scenario: Removed diagnostic plan is rejected
- **WHEN** a caller supplies the removed diagnostic plan option
- **THEN** the command rejects the option before network activity; normal browser Operations still support the selected readiness

### Requirement: Explicit bounded browser settling delay
The service SHALL accept a browser step with action `wait` and integer `duration_ms` from 1 through 30000 inclusive. The step SHALL reject selector and wait_for_response fields and other actions SHALL reject duration_ms. Wait steps SHALL count toward the existing sixteen-step limit and SHALL execute once in sequence on the current page before subsequent steps or extraction.

#### Scenario: Optional sections finish after mandatory content
- **WHEN** a caller requests DOMContentLoaded followed by a wait step
- **THEN** extraction runs after the requested delay even if optional sections are absent

#### Scenario: Shared deadline or cancellation interrupts the wait
- **WHEN** the overall operation deadline or caller cancellation occurs during a wait
- **THEN** the operation stops without running subsequent steps, extracting a partial result or replaying navigation or actions

#### Scenario: Initial refusal skips wait steps
- **WHEN** initial navigation returns 401, 403 or Cf-Mitigated, or diagnostics detects a challenge
- **THEN** existing refusal handling runs before every scenario step

#### Scenario: Removed diagnostic plans are rejected
- **WHEN** a caller supplies the removed diagnostic plan option
- **THEN** the command rejects the option before network activity; normal browser Operations still support wait steps and discovery does not insert them

### Requirement: Explicit browser response bytes
Browser SHALL accept body_encoding=base64 for one bodyless request GET without steps, result/results, wait_until or retry_policy. Success SHALL return padded base64 of Chromium's content-decoded bytes before DOM/charset conversion with a server-owned configurable output limit and confirmed network completion. Ordinary browser and plain SHALL remain unchanged.

#### Scenario: Binary and invalid UTF-8
- **WHEN** an authorized local source returns PNG or invalid UTF-8 bytes with HTTP 2xx
- **THEN** decoding body recovers those exact bytes and response body_encoding is base64

#### Scenario: Refusal or challenge
- **WHEN** any response is non-successful without a normal redirect, or contains Cf-Mitigated
- **THEN** status and headers return with empty body and no encoding, scripts, retries or extraction

#### Scenario: Limit and transport failure
- **WHEN** the decoded source exceeds the configured limit, is unavailable or interrupted, or the operation is cancelled or times out
- **THEN** a service error returns without partial encoded content

#### Scenario: Output limit and unavailable body
- **WHEN** Chromium buffers an intercepted response or aborts a download navigation
- **THEN** the output limit is not presented as a memory/read ceiling, and unavailable bodies fail without MIME overrides or fallback

#### Scenario: Native renderer isolation
- **WHEN** a successful body contains scripts or subresource references
- **THEN** scripts are disabled and iframe/img/meta-refresh requests are denied before transmission; only the first main frame and its HTTP redirect chain may supply response bytes

#### Scenario: Event queue overload
- **WHEN** the bounded CDP event queue is full
- **THEN** the listener cancels with a service error without blocking CDP replies or returning partial bytes, and cleanup closes the owned target before detaching interception

#### Scenario: Capture and attribution
- **WHEN** a body capture is in progress or the document references another frame or page
- **THEN** request denials continue and only the original main frame and linked redirected-request IDs can provide bytes

### Requirement: Owned browser operation resources
Each browser operation SHALL own its tab, event subscriptions, asynchronous workers and diagnostic cleanup. It SHALL stop these resources before returning without cancelling the shared Chromium process or another operation. Cancellation before startup SHALL NOT allocate a browser.

#### Scenario: Cancel one of two tabs
- **WHEN** concurrent isolated operations run and one caller cancels
- **THEN** that operation releases its resources, the other completes independently and a subsequent operation can use the shared process

#### Scenario: Diagnostic operation ends
- **WHEN** a diagnostic operation succeeds, fails or is cancelled
- **THEN** its browser subscriptions and asynchronous callbacks are stopped before the result is consumed

### Requirement: Final DOM regex matches
Browser named regex_matches SHALL apply the existing bounded RE2 matcher to UTF-8 serialized final html element outerHTML, including scripts, styles and comments inside that element. It SHALL reject selector and from and preserve plain pattern validation, cancellation, source, work, match and aggregate output bounds. It SHALL NOT fetch matched URLs.

#### Scenario: Gallery carriers
- **WHEN** final DOM includes matching addresses in script, style and comment carriers
- **THEN** matches are returned in DOM serialization order without another request
