## Why

Diagnose never exercises the path serve actually uses for `cloudflare: true`: asking FlareSolverr for a pass and applying its cookie and User-Agent to a plain fetch. The existing `flaresolverr` transport is a solver-owned reference on a loopback control fixture, so it cannot answer whether a real source behind Cloudflare (for example nowsecure.nl) can be fetched with a solved pass.

## What Changes

- `--url` discovery adds a `cloudflare` method between `tls_fingerprint` and `browser` when a solver endpoint is configured. The method solves a pass through FlareSolverr and applies it to a plain GET, exactly as serve does for `cloudflare: true`.
- `--flare-solverr` in `--url` mode selects the solver for the real target without requiring `--control-fixture` or loopback addresses. The solver-owned control fixture stays available behind explicit `--control-fixture`.
- A solved captcha is decided by the final plain response, not by the solver's own reply: 200 without `Cf-Mitigated` or challenge markers and with matching content. Anything else keeps the ladder moving to browser.
- The solver applies only to plain. Browser does not use it and remains the last rung.
- A successful cloudflare method exports a portable plain Operation with `cloudflare: true`.
- The method uses the shipped solver defaults (timeout, attempts, backoff), unchanged from serve. Diagnose adds no new tuning flags.
