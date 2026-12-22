## MODIFIED Requirements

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

