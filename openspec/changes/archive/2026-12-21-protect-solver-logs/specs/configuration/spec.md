## ADDED Requirements

### Requirement: Private FlareSolverr request bodies
The supplied Compose service and native managed FlareSolverr SHALL exclude INFO and DEBUG request body logs while retaining warnings and errors. Native management SHALL refuse to use an existing container with unsafe logging settings without deleting it. External endpoints SHALL remain under operator control.

#### Scenario: New service
- **WHEN** either launcher creates FlareSolverr
- **THEN** a synthetic proxy password in an incoming request does not appear in the informational Docker log

#### Scenario: Existing service
- **WHEN** a managed FlareSolverr has no explicit safe logging level
- **THEN** startup reports a configuration error before sending requests and status and stop remain available
