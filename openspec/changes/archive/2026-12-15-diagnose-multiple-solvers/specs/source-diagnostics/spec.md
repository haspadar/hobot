## MODIFIED Requirements

### Requirement: discover-cloudflare-pass

The diagnose ladder SHALL insert a `cloudflare` method between `tls_fingerprint` and `browser` when a solver endpoint is configured. The method SHALL try each configured solver in order and stop at the first solved pass. A refusal or failure SHALL NOT stop the ladder. A successful method SHALL export a plain Operation with `cloudflare: true`.

#### Scenario: Cloudflare is enough

- **WHEN** plain and fingerprinted attempts return no matching content and a configured solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare method and exports a plain Operation with `cloudflare: true`

#### Scenario: A later solver wins

- **WHEN** the first configured solver fails to solve and a later solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare method with the later solver's name and continues the ladder until that success

#### Scenario: Solve does not prove the fetch

- **WHEN** a solver replies ok but the pass-applied fetch does not return matching 2xx content without a challenge
- **THEN** the cloudflare method SHALL NOT count as successful and discovery tries the next solver

#### Scenario: Cloudflare is refused

- **WHEN** the pass-applied request returns 401/403, a Cf-Mitigated challenge or a recognized challenge body
- **THEN** the attempt is recorded as a refusal and discovery continues to the next solver and then to browser

#### Scenario: Browser is not solved

- **WHEN** only Chromium returns matching content
- **THEN** discovery reports browser and does not apply a solver pass to browser

### Requirement: real-solver-target

In `--url` mode, the solver endpoints SHALL come from the ordered `diagnose.solvers` list, or from the `--flare-solverr` flag when supplied. Each endpoint SHALL name a solver for the real target without requiring `--control-fixture` or loopback addresses. The solver-owned control fixture SHALL remain available only behind explicit `--control-fixture` with loopback endpoints. Solve attempts, timeout and backoff SHALL use the shipped serve defaults; diagnose SHALL NOT add tuning flags.

#### Scenario: Solver against a real source

- **WHEN** a caller supplies `--url https://example.com/ --flare-solverr http://127.0.0.1:8191` without `--control-fixture`
- **THEN** discovery runs the cloudflare method against the real target using that single endpoint

#### Scenario: Configured solver default

- **WHEN** `diagnose.solvers` lists several named endpoints and a caller supplies `--url https://example.com/` without `--flare-solverr`
- **THEN** discovery runs the cloudflare method trying each solver in list order until one succeeds

#### Scenario: Control fixture stays restricted

- **WHEN** a caller supplies `--control-fixture`
- **THEN** both solver and source must be loopback, as before, and the solver-owned reference runs without producing a replayable Operation
