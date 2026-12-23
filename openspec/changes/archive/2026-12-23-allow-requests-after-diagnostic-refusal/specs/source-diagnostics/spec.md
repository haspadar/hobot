## ADDED Requirements

### Requirement: Refusal classification is independent of request admission

Within an active diagnostic attempt, a previously observed refusal SHALL NOT block a later request that passes the existing request guards. Refusal classification SHALL remain sticky and SHALL NOT become success after a later permitted response. Initial GET, method restrictions including sticky unsafe state, child-target guards, cancellation and deadlines SHALL remain enforced. This SHALL NOT add retries, challenge waits, identity changes or changes to solvers, timeouts or /fetch.

#### Scenario: An error page loads an ordinary resource

- **WHEN** a headless or headed browser diagnostic receives a main-document refusal with an ordinary same-page resource
- **THEN** the permitted resource is requested and the attempt remains a refusal without a successful Operation

#### Scenario: An allowed HTTP request shares a refused trace

- **WHEN** a diagnostic HTTP request records a refusal and a separate permitted request uses the same trace
- **THEN** the second request reaches its fixture while the trace retains the refusal

#### Scenario: An unsafe method was observed

- **WHEN** a browser diagnostic has blocked an unsafe method
- **THEN** later requests remain blocked regardless of any refusal state
