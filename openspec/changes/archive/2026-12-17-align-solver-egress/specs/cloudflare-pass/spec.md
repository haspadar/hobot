## ADDED Requirements

### Requirement: Clearance requests use direct egress
Serve SHALL ignore environment proxies for solver-protected source requests and their redirects, matching discovery and managed solver direct egress. Ordinary requests SHALL retain their existing proxy behavior. External solver operators SHALL ensure that solver and service direct egress share a public IP. Explicit proxy routes SHALL remain incompatible with solver selection.

#### Scenario: Environment proxy and named solver
- **WHEN** an environment proxy is configured and a request selects a named solver
- **THEN** the pass-applied source request and redirects connect directly

#### Scenario: Legacy solver in a mixed chain
- **WHEN** a chain contains cloudflare:true and ordinary requests
- **THEN** only the protected request and its redirects bypass the environment proxy
