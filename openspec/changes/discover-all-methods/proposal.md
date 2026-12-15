## Why

`hobot diagnose --url` stops at the first working method, so a caller cannot compare browser-with-proxy against plain-direct, or see every solver result. The `--plan` explicit-comparison mode is unused. Folding everything into one mode that tries every method and reports all results, with runnable replay commands, is simpler and more honest.

## What Changes

- Rename the command `hobot diagnose` to `hobot discover` and drop `--plan`, `--select`, `--output`, `header_sets` and `step_sets`.
- `discover --url` tries every ladder rung — plain, fingerprint, each configured solver, browser — instead of stopping at the first success.
- The report lists every attempt with its outcome and emits a runnable serve command for each successful method.
- The shipped default solvers (`flaresolverr` 127.0.0.1:8191, `byparr` 127.0.0.1:8192) are tried out of the box.
