## ADDED Requirements

### Requirement: Requests select configured solvers explicitly
The service SHALL resolve request.solver through configured aliases, reject endpoint URLs and conflicting cloudflare fields before source I/O, and use no solver on omission. Deprecated cloudflare:true SHALL retain its configured legacy endpoint. Discovery JSON and curl SHALL preserve the selected alias. Native and Compose SHALL resolve the same aliases. Caches, coalescing and eviction SHALL be isolated by host and solver.

#### Scenario: Invalid selection
- **WHEN** a request supplies an unknown alias or both solver and cloudflare
- **THEN** the service rejects it before source I/O without falling back


#### Scenario: Two solvers on one host
- **WHEN** requests select different solvers for the same host
- **THEN** each uses its selected endpoint and independent clearance state
