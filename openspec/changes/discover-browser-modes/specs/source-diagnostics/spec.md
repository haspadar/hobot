## MODIFIED Requirements

### Requirement: Explicit diagnostic browser mode
Default container discovery SHALL capture headers headlessly and independently try headless Chromium and headed Chromium on private Xvfb for each eligible route. Browser operations SHALL carry browser_mode set to headless or headed. The API SHALL use that mode for that operation only, reject it outside browser mode, and preserve the service default if omitted. Existing budget, cancellation and unsafe method stops SHALL apply

#### Scenario: Default discovery without a display
- **WHEN** a default container run reaches both browser stages
- **THEN** report separate browser and browser_headed attempts and prefer headless on otherwise equal routes

#### Scenario: Headed display unavailable
- **WHEN** a private Linux display cannot be started
- **THEN** the headed attempt fails without falling back to headless

#### Scenario: Replay mode compatibility
- **WHEN** a caller omits browser_mode
- **THEN** the service keeps its configured browser behavior

#### Scenario: Explicit headed compatibility
- **WHEN** the operator supplies --headed
- **THEN** preserve headed capture and the headed-only browser stage

### Requirement: discover-cloudflare-pass

Discovery SHALL try each configured solver in order on direct HTTP, then on direct TLS fingerprint, before Chromium. Only matching source content proves success. Each successful operation SHALL identify the solver and include the fingerprint when used. Solver attempts SHALL NOT use proxy routes or run inside Chromium. The control fixture remains independent

#### Scenario: Two solvers succeed

- **WHEN** both solvers return passes that fetch matching content
- **THEN** both successes are reported and browser is attempted afterwards

#### Scenario: Cloudflare is enough

- **WHEN** plain and fingerprinted attempts return no matching content and a configured solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare success with a plain operation naming the solver, then continues to the next solver and browser

#### Scenario: A later solver wins

- **WHEN** the first configured solver fails to solve and a later solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare success with the later solver's name and continues through all remaining solvers and browser

#### Scenario: Solve does not prove the fetch

- **WHEN** a solver replies ok but the pass-applied fetch does not return matching 2xx content without a challenge
- **THEN** the cloudflare method SHALL NOT count as successful and discovery tries the next solver

#### Scenario: Cloudflare is refused

- **WHEN** the pass-applied request returns 401/403, a Cf-Mitigated challenge or a recognized challenge body
- **THEN** the attempt is recorded as a refusal and discovery continues to the next solver and then to browser

#### Scenario: Browser is not solved

- **WHEN** only Chromium returns matching content
- **THEN** discovery reports browser and does not apply a solver pass to browser
