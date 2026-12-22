## MODIFIED Requirements

### Requirement: Clearance requests use direct egress
For operations without a selected proxy endpoint, serve SHALL ignore environment proxies for solver-protected source requests and their redirects, matching discovery and managed solver direct egress. Ordinary requests SHALL retain their existing proxy behavior. External solver operators SHALL ensure that solver and service direct egress share a public IP.

#### Scenario: Environment proxy and named solver
- **WHEN** no endpoint is selected, an environment proxy is configured and a request selects a named solver
- **THEN** the pass-applied source request and redirects connect directly

#### Scenario: Legacy solver in a mixed chain
- **WHEN** a chain contains cloudflare:true and ordinary requests
- **THEN** only the protected request and its redirects bypass the environment proxy

#### Scenario: Automatic route for a solver
- **WHEN** the service selects a proxy automatically for a solver-protected operation
- **THEN** the solver and the source request use the same selected endpoint
