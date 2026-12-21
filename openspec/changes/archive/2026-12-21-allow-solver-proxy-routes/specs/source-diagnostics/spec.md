## MODIFIED Requirements

### Requirement: discover-cloudflare-pass

Discovery SHALL try each configured solver in order on each eligible route over HTTP, then over TLS fingerprint, before Chromium. Only matching source content proves success. Each successful operation SHALL identify the solver and include the fingerprint when used. Solver attempts SHALL use eligible proxy routes as well as direct routes, and SHALL NOT run inside Chromium. The control fixture remains independent

#### Scenario: Two solvers succeed

- **WHEN** both solvers return passes that fetch matching content
- **THEN** both successes are reported and browser is attempted afterwards

#### Scenario: Cloudflare is enough

- **WHEN** plain and fingerprinted attempts return no matching content and a configured solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare success with a plain operation naming the solver, then continues to the next solver and browser

#### Scenario: A later solver wins

- **WHEN** the first configured solver fails to solve and a later solver returns a pass that fetches matching content
- **THEN** discovery reports the cloudflare success with the later solver's name and continues through all remaining solvers and browser

#### Scenario: Solver through a proxy route

- **WHEN** a configured proxy route is selected and a solver returns a pass that fetches matching content through that route
- **THEN** discovery reports the cloudflare success naming the solver and the route, then continues through the remaining solvers and browser

#### Scenario: Solve does not prove the fetch

- **WHEN** a solver replies ok but the pass-applied fetch does not return matching 2xx content without a challenge
- **THEN** the cloudflare method SHALL NOT count as successful and discovery tries the next solver

#### Scenario: Cloudflare is refused

- **WHEN** the pass-applied request returns 401/403, a Cf-Mitigated challenge or a recognized challenge body
- **THEN** the attempt is recorded as a refusal and discovery continues to the next solver and then to browser

#### Scenario: Browser is not solved

- **WHEN** only Chromium returns matching content
- **THEN** discovery reports browser and does not apply a solver pass to browser
