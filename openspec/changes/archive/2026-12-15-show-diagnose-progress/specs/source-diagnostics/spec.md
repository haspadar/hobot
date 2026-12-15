## ADDED Requirements

### Requirement: Live discovery output
Interactive URL discovery SHALL show proxy checks, each active attempt with method, safe route, phase and elapsed time, then its outcome and the final selection or stop reason. It SHALL distinguish upstream refusals from connection failures without relying on color. NO_COLOR SHALL disable color. JSON and redirected output SHALL remain free of terminal controls and live updates.

#### Scenario: An attempt takes time
- **WHEN** an interactive attempt waits for an upstream response
- **THEN** its timer advances before completion and its result appears once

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

- **WHEN** a solver is explicitly selected
- **THEN** both endpoints must be loopback and the operator must confirm the fixture before any network call
- **AND** a solver result has no replayable Operation


#### Scenario: Discovery on a Linux server
- **WHEN** no display is available or the native Chromium launch fails on Linux
- **THEN** discovery SHALL try an isolated Xvfb display before giving up, without counting browser preparation as a source attempt
- **AND** Chromium SHALL close after header preparation and only reopen for a browser fetch if earlier methods fail
