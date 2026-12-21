## MODIFIED Requirements

### Requirement: Independent solver and source time allowances
Cloudflare discovery SHALL limit each solver call to 20 seconds and reserve the configured diagnostic attempts and intervening backoffs plus the request timeout, while retaining the shared budget and cancellation. The source SHALL receive its request timeout after solving. Ordinary methods, control fixtures and report fields SHALL remain unchanged. Replay SHALL use the combined timeout capped at 300000ms as a total budget shared by solver and source.

#### Scenario: Solver takes longer than the request timeout
- **WHEN** a loopback solver succeeds after the request timeout but within its own limit
- **THEN** discovery can fetch the source with its full request allowance and export a replayable success

#### Scenario: Shared budget expires during solving
- **WHEN** the shared budget expires or the caller cancels during solver work
- **THEN** discovery stops solver work and retains the existing stopping reason

#### Scenario: Discovery limits each solver call
- **WHEN** discovery starts a solver attempt
- **THEN** the client deadline and the requested solver timeout are 20 seconds or less
- **AND** the service retains its configured timeout for independently submitted operations

#### Scenario: Solver retries require explicit configuration
- **WHEN** a solver returns a temporary failure during discovery
- **THEN** the row ends after one call by default, both directly and through a proxy
- **AND** diagnose.solver_attempts accepts one to three calls per row independently of service retries
