## ADDED Requirements

### Requirement: Owned solver dependencies
Hobot SHALL provide distinct managed FlareSolverr and Byparr endpoints using pinned Docker images and dynamically allocated loopback ports. It SHALL verify ownership and image before reuse, report failures without substitution, and preserve external endpoints and disabling. Managed dependencies SHALL be prepared before ordinary discovery and managed serve startup, with preparation, status and stop commands.

#### Scenario: Independent installation
- **WHEN** unrelated applications occupy ports 8191 and 8192
- **THEN** managed solvers use independently allocated loopback ports and leave unrelated services unchanged

#### Scenario: Disabled dependency
- **WHEN** discovery has an empty solver list or serve has an empty solver endpoint
- **THEN** that command does not start a managed dependency

#### Scenario: Remote daemon
- **WHEN** the selected Docker daemon uses TCP or SSH
- **THEN** managed startup refuses before resolving a loopback endpoint and requires explicit external solver configuration

#### Scenario: Missing runtime
- **WHEN** Docker is unavailable
- **THEN** solver preparation reports an infrastructure failure without substituting a solver, while ordinary plain and browser methods remain available within their existing deadlines

#### Scenario: Discovery inside Compose
- **WHEN** discovery runs inside the supplied Compose service
- **THEN** it uses the two owned sidecar endpoints through its read-only user configuration without requiring a Docker CLI or daemon socket inside the container
