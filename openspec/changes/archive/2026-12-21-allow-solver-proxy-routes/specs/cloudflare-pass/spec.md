## MODIFIED Requirements

### Requirement: Clearance requests use direct egress
Serve SHALL ignore environment proxies for solver-protected source requests and their redirects, matching discovery and managed solver direct egress. Ordinary requests SHALL retain their existing proxy behavior. External solver operators SHALL ensure that solver and service direct egress share a public IP.

#### Scenario: Environment proxy and named solver
- **WHEN** an environment proxy is configured and a request selects a named solver
- **THEN** the pass-applied source request and redirects connect directly

#### Scenario: Legacy solver in a mixed chain
- **WHEN** a chain contains cloudflare:true and ordinary requests
- **THEN** only the protected request and its redirects bypass the environment proxy

## ADDED Requirements

### Requirement: Explicit proxy routes are honored by the solver
An explicit proxy route SHALL be honored by both the source request and the solver, so the clearance is earned through the same egress as the pass-applied request. The solver SHALL receive the route without URL credentials and with an explicit port; credentials SHALL be sent separately and rejected before contacting the solver if they cannot be represented unchanged. Solver redirects SHALL NOT be followed. Clearances SHALL be cached per host and proxy route.

#### Scenario: Solver through an explicit proxy route
- **WHEN** a request selects both a configured proxy route and a solver
- **THEN** the solver earns the clearance through that proxy and the pass-applied source request uses the same proxy

#### Scenario: Proxy routes isolate clearances
- **WHEN** two requests select different proxy routes for the same host
- **THEN** each route earns and caches its own clearance

#### Scenario: Solver endpoint redirects
- **WHEN** a solver endpoint answers with a redirect
- **THEN** Hobot does not follow it and does not forward proxy credentials

#### Scenario: Unrepresentable proxy credentials
- **WHEN** a proxy route carries credentials that cannot be sent unchanged
- **THEN** the request fails before contacting the solver
