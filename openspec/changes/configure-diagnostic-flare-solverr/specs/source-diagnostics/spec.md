## MODIFIED Requirements

### Requirement: real-solver-target

In `--url` mode, the solver endpoint SHALL come from the `--flare-solverr` flag or, when the flag is absent, the `diagnose.flare_solverr` user setting. It SHALL name the solver for the real target without requiring `--control-fixture` or loopback addresses. The solver-owned control fixture SHALL remain available only behind explicit `--control-fixture` with loopback endpoints. Solve attempts, timeout and backoff SHALL use the shipped serve defaults; diagnose SHALL NOT add tuning flags.

#### Scenario: Solver against a real source

- **WHEN** a caller supplies `--url https://example.com/ --flare-solverr http://127.0.0.1:8191` without `--control-fixture`
- **THEN** discovery runs the cloudflare method against the real target

#### Scenario: Configured solver default

- **WHEN** `diagnose.flare_solverr` is set and a caller supplies `--url https://example.com/` without `--flare-solverr`
- **THEN** discovery runs the cloudflare method against the real target using the configured endpoint

#### Scenario: Control fixture stays restricted

- **WHEN** a caller supplies `--control-fixture`
- **THEN** both solver and source must be loopback, as before, and the solver-owned reference runs without producing a replayable Operation
