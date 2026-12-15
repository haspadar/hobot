## Why

A single solver can fail where another copes — FlareSolverr and Byparr each handle different challenge profiles. URL discovery should try every configured solver in order so the pass is earned when at least one succeeds.

## What Changes

- `diagnose.solvers` replaces the single `diagnose.flare_solverr` setting: an ordered list of named endpoints. Order is the attempt priority.
- The `cloudflare` discovery method tries each configured solver in order and stops at the first solved pass, recording the solver name in the attempt.
- `--flare-solverr` remains a single-endpoint override for one run.
- Serve is unchanged.
