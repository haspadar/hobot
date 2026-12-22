# cloudflare-pass Specification

## Purpose

Provide reusable Cloudflare clearance for protected plain HTTP requests through a bounded external solver, a per-host cache and request-specific pass application and eviction.

## Requirements

### Requirement: The solver obtains a clearance
The solver SHALL pass the Cloudflare challenge for the supplied URL and return cookies joined into one string and a User-Agent. Failures SHALL expose stable reasons without target URLs or arbitrary solver refusal text, preserving wrapped error identity internally.

#### Scenario: The solver returned a clearance
- **WHEN** the solver is given a URL protected by Cloudflare
- **THEN** it returns cookies as a name=value string and a User-Agent

#### Scenario: The solver refused the request
- **WHEN** the solver cannot pass the challenge
- **THEN** the call returns a stable solver refusal reason without the URL or solver-provided text

### Requirement: Clearance is cached per host

The same clearance SHALL be reused across all URLs on a host without solving the challenge again.

#### Scenario: Multiple URLs on one host

- **WHEN** multiple URLs on one host are requested
- **THEN** the solver is called once per host

#### Scenario: Clearance eviction

- **WHEN** a host clearance is evicted
- **THEN** the next request to that host obtains a new clearance

### Requirement: Clearance is applied to HTTP requests

The clearance SHALL be applied to every HTTP request as `Cookie` and `User-Agent` headers.

#### Scenario: Request with clearance

- **WHEN** an HTTP request is sent through a chain with clearance
- **THEN** the request is sent with the clearance `Cookie` and `User-Agent` headers

#### Scenario: Failure evicts clearance

- **WHEN** a request using clearance fails
- **THEN** the clearance is evicted and the next attempt obtains a fresh one

### Requirement: Solve attempts and shared work are bounded independently

Each solver attempt SHALL enforce its configured timeout locally (at least 1ms). Shared work SHALL have its own finite timeout independent of all caller contexts. Only temporary solver errors SHALL be retried. A pass SHALL contain both a nonempty cf_clearance and User-Agent.

#### Scenario: Leader leaves shared solve

- **WHEN** the first caller cancels while another caller waits
- **THEN** the first caller returns its own cancellation and the other caller receives the shared result

### Requirement: Pass eviction follows each outgoing request

The service SHALL apply and evict a pass at the individual outgoing request boundary, preserving the operation cookie jar. Eviction SHALL follow a network failure or a 403/Cf-Mitigated response, excluding caller cancellation and result processing errors.

#### Scenario: Intermediate challenge

- **WHEN** an intermediate protected request returns a challenge and a later request returns 200
- **THEN** the challenged host pass is evicted

#### Scenario: Unrelated or local failure

- **WHEN** a later unprotected request fails or JSON extraction fails after HTTP 200
- **THEN** the successfully used pass remains cached

### Requirement: Requests select configured solvers explicitly
The service SHALL resolve request.solver through configured aliases, reject endpoint URLs and conflicting cloudflare fields before source I/O, and use no solver on omission. Deprecated cloudflare:true SHALL retain its configured legacy endpoint. Discovery JSON and curl SHALL preserve the selected alias. Native and Compose SHALL resolve the same aliases. Caches, coalescing and eviction SHALL be isolated by host and solver.

#### Scenario: Invalid selection
- **WHEN** a request supplies an unknown alias or both solver and cloudflare
- **THEN** the service rejects it before source I/O without falling back

#### Scenario: Two solvers on one host
- **WHEN** requests select different solvers for the same host
- **THEN** each uses its selected endpoint and independent clearance state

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
