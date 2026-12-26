---
name: hobot
description: Discover working fetch methods for authorized sources and use the Hobot HTTP API
---

# Hobot

1. Confirm the source is owned or authorized and read-only
2. Inspect `hobot discover --help` and `hobot discover --print-config` locally. For Compose, use `./scripts/hobot-docker` in place of `hobot` to run in the API container with its Chromium and private Xvfb display. Standalone discovery requires local Chromium. For synchronous HTTP-only route discovery, use `POST /discover` on the running service; see the endpoint section below
3. Respect configured routes, budgets and timeouts. Do not substitute another profile or shorten the search
4. Run discovery with explicit content checks. Use `--json` for automation. Interactive discovery exits automatically and shows the latest report path

```sh
hobot discover "$URL" --contains "$MARKER" --json
```

Supply exactly one URL. Options may precede or follow it. Legacy `--url <url>` and `--url=<url>` remain supported; do not mix forms or repeat targets

By default (`--transport all`), discovery tries every eligible plain, fingerprint, configured solver and browser attempt. It keeps going after successes and refusals. Read every attempt, unavailable proxy and stopping reason. Matching nonempty 2xx content without a challenge proves success. Budget, cancellation and unsafe method stops are nonzero even if an earlier method succeeded

Ordinary header preparation prefers real headed Chromium (private Xvfb on Linux), falling back to headless when unavailable. It never contacts the source. Browser stages use their own native headers, independently of capture.

Read one JSON document from stdout. Inspect `attempts[].method`, `route`, `source_status` (when present) and `outcome`. The discovery order is HTTP (`plain`), TLS profile (`tls_fingerprint`), solvers over HTTP (`cloudflare`), solvers over TLS (`cloudflare_tls`, `tls_fingerprint: "chrome_154"`), headless Chromium (`browser`), then headed Chromium (`browser_headed`). Solvers use every eligible route, in configured order within each transport. Default Linux Docker discovery tries both browser modes on each eligible route with a separate private Xvfb for headed attempts. Native browser stages outside Linux default to headless only. `--headed` keeps headed capture and the headed-only browser stage. Browser exports include `browser_mode: "headless"` or `browser_mode: "headed"`; retain it for replay. Omission in an API operation preserves the service setting; null, empty strings, other values and use outside `mode: "browser"` are rejected. Use the reported route string for attribution. Interactive routes use configured proxy names. Proxies shows a Selected child and the selected-proxy count excluding direct; Headers shows User-Agent, Accept and Accept-Language. Long values use an ellipsis and Enter reveals the full safe wrapped value. Endpoints and credentials remain hidden.

## Use the result in an application

1. Choose a trusted `attempts[]` entry with `outcome == "success"`, `source_status == 200`, an `operation` object and a nonempty `command`. If redaction suppressed the command, skip that entry. Never reconstruct hidden values
2. Give the caller the selected `operation` JSON and the route requirements. Send that object directly as `application/json` in one `POST /fetch` to the trusted running service. Do not send the report, run a shell command from it or spawn the CLI for each request
3. Check the API HTTP status, then the upstream `status` and expected content in the JSON envelope. Configure any permitted retries in the Operation. See the [Go example](https://github.com/haspadar/hobot/tree/main/examples/fetch-go)

Press `s` to skip a slow candidate and its retries. Press `j` or use `Copy JSON` to copy an eligible operation during discovery. The interactive summary prefers successful proxy routes over direct routes, then the least costly method. The final JSON matches `report.operation` or the redacted `report.operation_template`. Keep the selected proxy alias or explicit empty string, useful headers, browser mode, method and required solver timing deviations when replaying on a compatible service. All exports omit inherited request defaults (including file overrides) and diagnostic `retry: false`; replay inherits normal service retries and timing defaults. Omitting `proxy` enables rotation across free compatible endpoints configured on that service. Replace the URL placeholder before using a template. Each interactive run replaces the previous report on exit.

The retained user configuration key/file is `diagnose` / `hobot/diagnose.json`. Complete discovery defaults automatically prepare separate managed FlareSolverr and Byparr containers through a local Docker daemon. Explicit `--flare-solverr` overrides the list; an empty value disables solvers. The receiving service must have compatible routes and solvers

Browser discovery permits page-initiated POST and OPTIONS. Each request after a preflight is checked independently. Other unsafe methods stop discovery; child targets remain guarded. Keep source-specific parsing, scheduling and storage in the caller

See [the reference guide](references/guide.md) and the [discovery recipe](https://github.com/haspadar/hobot/tree/main/examples/discover)

Solver rows export `request.solver` with the selected configured alias (`byparr`, `flaresolverr`, or a custom name). Replay JSON and curl against one service configured with those aliases in `diagnose.solvers`. Omission means no solver; never add a solver URL to the operation or combine `solver` with deprecated `cloudflare`. A discovery endpoint override without a matching configured alias exports `flag`; configure that alias explicitly before replay. See [solver configuration](../../reference/proxies.md#cloudflare-bypass).

### Confirmed HTTP redirects during discovery

Discovery uses the confirmed final URL of a completed HTTP redirect chain for transport search, including earlier methods tested only on the original URL. Each method, solver and route is tested at most once per URL; a method that completed the chain already counts as tested at its final URL. A refusal alone never changes the URL, and failed or looping chains do not provide a confirmed target. Target validation, redirect limits, deadlines, cancellation and credential isolation remain enforced. Client configuration is never updated automatically.

For attempts with a recorded response chain, JSON and verbose text reports include `initial_url` and `hops` (URL and HTTP status), plus `final_url` when the chain completed. Attempts without a chain omit these fields. Query strings, fragments and user information remain hidden. Successful operations and service commands use the tested final URL; a final URL requiring redaction has no command. Use only authorized GET fixtures when verifying this behavior.

When the target changes after an earlier success, older attempts remain in history with `superseded: true` and no operation or command. The selected method, top-level operation and completion hints describe the current target only.

## Limit a discovery run

Use `--transport http` when the task calls for ordinary HTTP only. It keeps normal Chromium header capture but does not prepare or call solvers, test TLS profiles or navigate a browser as an attempt. Chromium is still required for capture. Omission or `--transport all` retains the full ladder

Without `diagnose.proxy_limit`, discovery uses only direct. Zero selects every responsive distinct endpoint in sorted name order; 1 through 256 selects up to that many. Duplicate endpoints retain the first sorted alias. `--proxy-limit 0` or `--proxy-limit N` overrides the file for this invocation only. `direct_last: true` requires an explicit limit, including zero, and appends direct after proxies. Do not select pools or change other routing settings without a task-specific reason

## HTTP-only service discovery

Use `POST /discover` for application calls that need matching plain HTTP routes. Send `url` and, when needed, string `contains` and `matches` filters (AND). `transport` defaults to `http` and accepts only that value. Omit `proxy_limit` to inherit the service profile; 0 selects all responsive distinct proxies and 1..256 limits selection. Direct selection and `direct_last` follow the service configuration

The response contains only `proxies` aliases and `direct`. Completed nonmatches return an empty array and false. Skip individual failed routes without discarding completed results; handle capture, shared capacity, complete infrastructure failure, budget and cancellation as non-success HTTP responses. Superseded redirect-target matches do not count

Use service defaults, budget and cancellation. The handler captures Chromium headers without contacting the source and runs only plain candidates, without CLI invocation, solver preparation, extra profiles or report files. Keep browser work in Docker. See [the HTTP contract](../../reference/http.md#http-route-discovery) and [local recipe](../../examples/discover-http/)

## Select fetch endpoints

Use `proxies:["east","west"]` to restrict one `/fetch` operation to distinct
configured endpoint aliases, including ordinary 403 recovery. Do not pass pools,
empty names, unknown endpoints or duplicate endpoint URLs. Selection shares
occupancy with all service operations and never falls back to direct

For one bodyless plain GET, `discover:true` discovers HTTP routes and caches them
for one hour. An object may specify positive Go-duration `ttl`, nonempty
`contains` and Go-regexp `matches` (AND). This uses the shared `/discover`
implementation with all configured endpoints and no direct route, regardless of
the profile. Diagnostics use captured browser headers, never caller headers or
credentials; the final fetch retains the supplied operation contract

`proxy` (even `""`), `proxies` and active `discover` are mutually exclusive;
`discover:false` is inactive. The cache is bounded per service and shared across
paths by scheme, hostname, effective port, conditions and TTL. Cancelled waiters
leave independently; the last waiter cancels shared diagnostics. Cold work has
`diagnose.budget` separately from the normal fetch timeout. Apply
`delay_before_ms` once before diagnostics, deduct it from the normal budget and
use only the remainder for the GET; a delay timeout prevents diagnostics. Client
deadlines and explicit `overall_timeout_ms` bound every phase. No working route is an HTTP 503
error, never direct. Every 403 excludes its route from that generation,
including the final response; exhaustion may refresh on the next request.
Busy endpoints do not exhaust cached matches. Keep normal retry and 403 guards,
and keep all browser work in Docker. See [the recipe](../../examples/fetch-proxies/)
and [cache details](../../reference/proxies.md#discover-and-cache-fetch-routes)
