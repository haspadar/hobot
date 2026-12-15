---
name: hobot
description: Discover working fetch methods for authorized sources and use the Hobot HTTP API
---

# Hobot

1. Confirm the source is owned or authorized and read-only
2. Inspect `hobot discover --help` and `hobot discover --print-config` locally. Discovery needs the native CLI, Chromium (headless by default; --headed needs a display or Xvfb on Linux); the service has no discovery endpoint
3. Respect configured routes, budgets and timeouts. Do not substitute another profile or shorten the search
4. Run discovery with explicit content checks. Use `--json` for automation; interactive reports wait for q/Esc, or use `--auto-exit` to skip that wait

```sh
hobot discover "$URL" --contains "$MARKER" --json
```

Supply exactly one URL. Options may precede or follow it. Legacy `--url <url>` and `--url=<url>` remain supported; do not mix forms or repeat targets

Discovery tries every eligible plain, fingerprint, configured solver and browser attempt. It keeps going after successes and refusals. Read every attempt, unavailable proxy and stopping reason. Matching nonempty 2xx content without a challenge proves success. Budget, cancellation and unsafe method stops are nonzero even if an earlier method succeeded

With `--json`, each successful replayable attempt includes a self-contained Operation and a runnable serve curl command; no local replay records are created. Interactive human output instead lists `hobot fetch --replay <id>` for safe matching HTTP 200 variants, stored privately for seven days. Replay executes locally with the original method, headers and configured route; it needs the original named solver with an unchanged endpoint for Cloudflare. Do not copy machine-local IDs into agent workflows. Human TTY output supports `d` to toggle safe details and honors `NO_COLOR`. For JSON curl commands, choose the appropriate successful attempt and run it against a service with compatible routes and solvers. Query or fragment redaction suppresses replay commands. Do not reconstruct hidden values from reports

The retained user configuration key/file is `diagnose` / `hobot/diagnose.json`. Defaults try flaresolverr on port 8191 and byparr on port 8192. Explicit `--flare-solverr` overrides the list; an empty value disables solvers. A JSON cloudflare Operation replays through `/fetch` using the receiving service's solver configuration; local replay requires the original named diagnostic solver

Page-initiated POST is allowed in browser discovery. Other unsafe methods stop discovery; child targets remain guarded. Keep source-specific parsing, scheduling and storage in the caller

See [the reference guide](references/guide.md) and the [discovery recipe](https://github.com/haspadar/hobot/tree/main/examples/discover)
