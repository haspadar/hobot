## ADDED Requirements

### Requirement: Run CLI operations inside the API container
The Compose launcher SHALL execute discovery and fetch in the running Hobot API container using the same installed binary. The API, discovery and fetch SHALL load the same read-only profile by default. The launcher SHALL preserve arguments, streams, interactive terminal support and exit status, without starting native Chromium or mounting a Docker socket

#### Scenario: Discovery in the background
- **WHEN** an operator requests headed discovery without a host display
- **THEN** Chromium runs on a private Xvfb display inside the service container

#### Scenario: Share interactive reports
- **WHEN** a writable report directory is configured and mounted at the same path on the host and in the container
- **THEN** interactive discovery replaces report.json there and displays a path usable from the host

#### Scenario: Service not running
- **WHEN** the service container is absent
- **THEN** the launcher returns an error without falling back to host execution
