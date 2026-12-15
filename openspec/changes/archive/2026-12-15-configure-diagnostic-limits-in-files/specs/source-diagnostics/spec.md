## ADDED Requirements

### Requirement: configure-diagnostic-limits-in-files
Diagnose SHALL take budgets, request timeouts and automatic route limits from configuration only. Only the standard user file may override shipped diagnose settings. No path override is accepted. Serve and fetch SHALL retain their existing flags.

#### Scenario: Consumer contract
- **WHEN** a caller supplies --budget, --timeout-ms, --idle-timeout-ms , --config or --proxy-config to diagnose
- **THEN** the command fails before starting any request
