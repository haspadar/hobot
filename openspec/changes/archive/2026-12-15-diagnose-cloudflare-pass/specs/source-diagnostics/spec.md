## ADDED Requirements

### Requirement: discover-cloudflare-pass

The diagnose ladder SHALL insert a `cloudflare` method between `tls_fingerprint` and `browser` when a solver endpoint is configured. The method SHALL request a pass from the solver and apply it to a direct plain GET, matching serve behavior for `cloudflare: true`. A refusal or failure SHALL NOT stop the ladder. A successful method SHALL export a plain Operation with `cloudflare: true`.

#### Scenario: Cloudflare is enough

- **WHEN** plain and fingerprinted attempts return no matching content and a configured solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare method and exports a plain Operation with `cloudflare: true`

#### Scenario: Solve does not prove the fetch

- **WHEN** the solver replies ok but the pass-applied fetch does not return matching 2xx content without a challenge
- **THEN** the cloudflare method SHALL NOT count as successful

#### Scenario: Cloudflare is refused

- **WHEN** the pass-applied request returns 401/403, a Cf-Mitigated challenge or a recognized challenge body
- **THEN** the attempt is recorded as a refusal and discovery continues to browser

#### Scenario: Browser is not solved

- **WHEN** only Chromium returns matching content
- **THEN** discovery reports browser and does not apply a solver pass to browser

### Requirement: real-solver-target

In `--url` mode, `--flare-solverr` SHALL name the solver endpoint for the real target without requiring `--control-fixture` or loopback addresses. The solver-owned control fixture SHALL remain available only behind explicit `--control-fixture` with loopback endpoints. Solve attempts, timeout and backoff SHALL use the shipped serve defaults; diagnose SHALL NOT add tuning flags.

#### Scenario: Solver against a real source

- **WHEN** a caller supplies `--url https://example.com/ --flare-solverr http://127.0.0.1:8191` without `--control-fixture`
- **THEN** discovery runs the cloudflare method against the real target

#### Scenario: Control fixture stays restricted

- **WHEN** a caller supplies `--control-fixture`
- **THEN** both solver and source must be loopback, as before, and the solver-owned reference runs without producing a replayable Operation

## MODIFIED Requirements

### Requirement: Automatic fetch-method discovery by URL

The diagnose CLI SHALL accept a `--url` mode, mutually exclusive with `--plan`, that discovers the minimal working fetch method for one URL by trying an escalating ladder over the configured routes and stopping at the first success. Each method SHALL use eligible selected routes. Direct access after proxies requires direct_last=true. A refusal or any other failed attempt SHALL be recorded and SHALL NOT stop the ladder.

#### Scenario: Plain is enough

- **WHEN** a plain request returns real content
- **THEN** the CLI reports the plain method and does not fetch the page in a browser

#### Scenario: Browser headers are enough

- **WHEN** at least one route is eligible
- **THEN** discovery SHALL intercept and abort a headed Chromium navigation before the first source request and reuse its User-Agent and any available Accept and Accept-Language values on plain and fingerprint attempts
- **AND** if capture fails or the user agent is absent, headless or the Go default, discovery SHALL report headers_unavailable with zero source attempts

#### Scenario: Fingerprint is enough

- **WHEN** plain returns no matching content without an access refusal but a fingerprinted request returns real content
- **THEN** the CLI reports the fingerprinted method and exports an Operation with `tls_fingerprint`

#### Scenario: Refusal is not success

- **WHEN** a method returns a 401/403 status, a Cf-Mitigated challenge, or a recognized challenge body
- **THEN** that method SHALL NOT count as successful and discovery SHALL continue with the next route or method

#### Scenario: Proxies precede direct

- **WHEN** configured proxy routes are selected for discovery and a method does not succeed
- **THEN** that method SHALL be tried through eligible selected proxies, followed by direct access only when direct_last is enabled

#### Scenario: Full browser is required

- **WHEN** only a Chromium request returns real content
- **THEN** the CLI reports the browser method

#### Scenario: Exact content check

- **WHEN** `--contains` is supplied and a method's body does not contain that text
- **THEN** that method SHALL NOT count as successful

#### Scenario: Discovery uses shared bounds

- **WHEN** the overall budget or cancellation is reached
- **THEN** discovery does not start another stage and reports why it stopped

#### Scenario: Public report excludes query

- **WHEN** a result is reported for a URL with a public query or fragment
- **THEN** text and JSON omit those values and the report omits the replay command

#### Scenario: Solver is local reference only

- **WHEN** a solver is explicitly selected as a control fixture
- **THEN** both endpoints must be loopback and the operator must confirm the fixture before any network call
- **AND** a solver result has no replayable Operation

#### Scenario: Discovery on a Linux server

- **WHEN** no display is available or the native Chromium launch fails on Linux
- **THEN** discovery SHALL try an isolated Xvfb display before giving up, without counting browser preparation as a source attempt
- **AND** Chromium SHALL close after header preparation and only reopen for a browser fetch if earlier methods fail
