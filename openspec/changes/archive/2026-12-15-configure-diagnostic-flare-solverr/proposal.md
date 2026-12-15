## Why

Requiring `--flare-solverr` on every diagnose run is noisy: the solver endpoint is deployment configuration, not per-run intent. A caller should be able to run `hobot diagnose --url <target>` and have the configured solver used automatically.

## What Changes

- `--url` discovery resolves the solver endpoint from `--flare-solverr` first, then from the `diagnose.flare_solverr` user setting.
- The `--control-fixture` reference still requires an explicit solver endpoint and loopback addresses, unchanged.
- Solve attempts, timeout and backoff keep the shipped serve defaults; diagnose adds no tuning flags.
