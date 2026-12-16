## ADDED Requirements

### Requirement: Readable discovery method and route columns
Interactive discovery and its restored terminal rows SHALL show aligned method and route columns. Methods SHALL distinguish HTTP, TLS profile, Solver and Chromium. Proxy numbers SHALL remain stable across stages and skipped routes. Expanded details SHALL explain transport and solver role.

#### Scenario: Mixed routes
- **WHEN** discovery tries plain, fingerprint, solver and browser stages
- **THEN** each started and completed row shows its method and route with stable proxy numbers
- **AND** expanding a proxy row reveals its alias and expanding a solver row explains its Cloudflare role

#### Scenario: Narrow terminal
- **WHEN** a terminal is resized to 24 columns
- **THEN** status and distinguishable method remain visible, with full route details on expansion
- **AND** wider terminals retain routes, elapsed time and copy hints as space permits

### Requirement: Safe route labels
Collapsed interactive rows SHALL omit proxy aliases and endpoints. Solver labels SHALL use bounded safe names with distinct numbered fallbacks. The collapsed proxy summary SHALL contain counts only. Requests, JSON, redirected output, copy actions, colors and native interaction SHALL remain unchanged.

#### Scenario: Solver identity
- **WHEN** the configured solver name is FlareSolverr or Byparr
- **THEN** the row shows that safe name beside Solver
- **AND** other names receive stable numbered labels without exposing endpoints
