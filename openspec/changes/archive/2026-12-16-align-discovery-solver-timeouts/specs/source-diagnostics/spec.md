## ADDED Requirements

### Requirement: Independent solver and source time allowances
Cloudflare discovery SHALL reserve shipped solver attempts and backoffs plus the request timeout, while retaining the shared budget and cancellation. The source SHALL receive its request timeout after solving. Ordinary methods, control fixtures and report fields SHALL remain unchanged. Replay SHALL use the combined timeout capped at 300000ms as a total budget shared by solver and source.

#### Scenario: Solver takes longer than the request timeout
- **WHEN** a loopback solver succeeds after the request timeout but within its own limit
- **THEN** discovery can fetch the source with its full request allowance and export a replayable success

#### Scenario: Shared budget expires during solving
- **WHEN** the shared budget expires or the caller cancels during solver work
- **THEN** discovery stops solver work and retains the existing stopping reason
