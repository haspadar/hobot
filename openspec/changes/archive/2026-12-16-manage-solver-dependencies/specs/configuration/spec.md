## ADDED Requirements

### Requirement: Owned solver dependencies
Hobot SHALL provide distinct managed FlareSolverr and Byparr endpoints using pinned Docker images and dynamically allocated loopback ports. It SHALL verify ownership and image before reuse, report failures without substitution, and preserve external endpoints and disabling. Managed dependencies SHALL support explicit preparation, status and stopping.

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

### Requirement: Dependency startup preserves ordinary service availability
Discovery SHALL prepare configured managed dependencies within its total budget before fetching. Native serve SHALL listen without waiting for Docker and prepare a selected managed dependency only when a request uses that solver, within the caller deadline.

#### Scenario: Ordinary service without ready Docker
- **WHEN** native serve starts and Docker is missing, slow or has no solver images
- **THEN** ordinary requests are served without starting Docker preparation

#### Scenario: First managed solver use
- **WHEN** an operation needs its configured managed solver
- **THEN** Hobot prepares that dependency automatically within the operation deadline
