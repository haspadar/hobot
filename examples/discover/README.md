# Discover an authorized source

```sh
go build -o /tmp/hobot ./cmd/hobot
go run ./examples/discover -hobot /tmp/hobot -json
# In a foreground terminal, omit -json to inspect the interactive tree
go run ./examples/discover -hobot /tmp/hobot
```

The recipe starts a read-only loopback fixture and runs discovery with an isolated user configuration and solvers disabled, so it contacts only that fixture. Add `-javascript` to require browser rendering for the content check. Chromium is required; header capture falls back to headless without a working display or Xvfb

## Guide for agents

```sh
hobot discover https://example.com/ --contains 'Example Domain' --json
```

Use `hobot discover <url> [options]`; options can precede or follow the URL. The legacy `--url <url>` and `--url=<url>` forms remain supported. Missing targets, extra addresses and mixing forms are rejected without printing supplied values. `--help` and `--print-config` do not require a URL

Discovery prefers real headed Chromium headers, using private Xvfb on Linux when needed, and falls back to native headless capture if unavailable. Capture aborts before contacting the source. It then tries every eligible route for plain, TLS fingerprint, each configured Cloudflare solver in order, and browser. It continues after success, refusal, mismatch and transport failure. Unreachable routes are skipped after a connection failure. Solvers run on eligible proxy routes and direct; browser excludes credentialed proxies. No successful method shortens the search, including when every proxy probe failed and direct_last permits direct

Success requires nonempty matching 2xx content without a challenge. During discovery, press `s` or click Skip to skip the current row and its retries. Expand a safe matching HTTP 200 row to inspect JSON or press `j` to copy it. On completion or Ctrl+C the terminal shows the preferred API operation when available and the latest report path. Proxied matches take precedence over direct matches. See [interactive discovery](../../reference/cli.md) for the selection order and report storage.

Redirected default output retains only proxy count, matching methods and stop reason. Add `-v` for the previous ordered attempt progress, safe routes, source status and outcomes, or `-vv` for full safe details and runnable serve curl commands. Redirected output contains no terminal controls and redirected stdin is never captured. JSON always lists every started attempt in order and each successful replayable attempt's Operation and command (`operation` and `command` on the attempt), even with `-v` or `-vv`, without writing local records. The top-level method and operation describe the first success for compatibility. Failed attempts have no command. A completed run exits zero if any method succeeded; budget, cancellation or an unsafe method stop remains nonzero even after an earlier success. Text reports actual failure counts, so three timeouts without responses say `3 attempts timed out` rather than claiming a content mismatch; the JSON `no_match` stop code remains stable

JSON and `-vv` curl commands post to `http://127.0.0.1:3030/fetch` and require `hobot serve` with compatible named proxies and solver configuration. A solver success exports a plain Operation with `request.solver` set to the selected configured alias. JSON and curl preserve that choice; the receiving service must configure that alias, and rejects unknown names.

All client exports omit inherited `timeout_ms` and `idle_timeout_ms` (including `request_defaults` from a file) and diagnostic `retry: false`, so replay uses normal service defaults and retries. Solver exports retain a combined timeout only when it differs from the inherited request timeout. Direct operations retain `proxy: ""`; named routes, safe headers, methods and browser modes remain. Ordinary user-supplied values and old reports are unchanged

Reports omit bodies, cookies, raw errors and URL query/fragment values. A redacted URL cannot be copied. Avoid secrets in URLs or ordinary headers: name filtering cannot detect arbitrary secrets

Browser requests retain refusal/challenge detection and child-target protection. Only the exact Chromium-owned `browser_ui` omnibox target is exempt. Other attached targets report `child_target_blocked`. Unsafe network methods stop discovery; page-initiated POST remains allowed in the browser attempt. A document refusal takes precedence over a child-target outcome. Use authorized read-only pages: GET and repeated browser actions can have side effects

## Combine URL content checks

```sh
hobot discover https://example.com/ \
  --contains 'Example' --not-contains 'Access denied' \
  --matches 'Domain' --not-matches 'captcha' --json
```

Repeated conditions use AND semantics. Substrings are case-sensitive; patterns use Go regexp. Empty values and invalid patterns fail before requests. The first failed condition is identified by flag and occurrence without revealing its value

## Persistent diagnostic routes

The configuration key and filename remain `diagnose` for compatibility. `discover` reads only `os.UserConfigDir()/hobot/diagnose.json`, ignoring the working directory. Missing configuration uses shipped defaults; invalid or unreadable configuration fails before requests. `--print-config` prints effective redacted settings. The file, budget and request timeout have no CLI overrides; `--proxy-limit` overrides route count only for the current run

```json
{
  "diagnose": {
    "budget": "5m",
    "solvers": [
      {"name": "flaresolverr", "url": "http://flaresolverr.hobot.invalid"},
      {"name": "byparr", "url": "http://byparr.hobot.invalid"}
    ]
  }
}
```

Both managed solvers ship as defaults and are prepared automatically before default complete discovery within its total budget; `--transport http` skips solver preparation entirely. A Docker or startup failure marks the affected solver unavailable; plain and browser methods remain available within the remaining budget. Use external endpoints to bypass management or an empty list to disable it. `--flare-solverr URL` replaces the list with one endpoint; `--flare-solverr=` disables it. Solve timeout, retry count and backoff use shipped serve defaults. The real target requires no control confirmation. `--control-fixture --flare-solverr URL` instead runs the solver-owned reference, requires loopback source and solver endpoints, and has no replayable Operation

Without `diagnose.proxy_limit`, discovery uses direct access only. Set zero for all responsive distinct endpoints or a limit from 1 through 256 to probe distinct configured endpoints concurrently and select responsive routes in alias order. Unavailable aliases are reported in full text and JSON and do not consume the limit. `direct_last: true` requires an explicit limit, including zero, and permits direct after proxies. With no responsive proxy, this permission still runs the entire direct ladder. Pools are not selected

Use inline `proxies` or an absolute `diagnose.proxy_config` legacy proxy file, never both. The referenced file is read at startup. Protect these files because endpoints may contain credentials. The shared budget defaults to five minutes; request defaults use `request_defaults`. No attempt-count cap or explicit plan mode exists

For deliberate headed diagnostics, use `hobot discover <url> --headed`. Both header capture and browser attempts then use headed Chromium; Linux needs a display or Xvfb. Headless preserves its real User-Agent and page JavaScript identity and may receive different content or refusals. Serve has an independent headed setting

Interactive attempt rows separate the method (HTTP, TLS profile, Solver or Chromium) from the route (direct, configured proxy name, safe solver name, or a proxy-plus-solver pair). Proxies initially shows a Selected child with names; Headers shows User-Agent, Accept and Accept-Language. Long values use an ellipsis; Enter expands the complete wrapped value. Endpoints and credentials never appear in collapsed or expanded rows. Solver rows use FlareSolverr or Byparr, with numbered fallbacks for other names. Expanded details explain the method and Cloudflare solver role. Narrow terminals prioritize status and method; routes, elapsed time and JSON hints appear as space permits. The same columns remain after closing the interactive report. JSON and redirected output retain their existing contract

Header capture is independent of browser stages: headless and headed navigations keep their own native network and JavaScript identities. Captured headers are reused only by plain transports, never across browser modes

## HTTP-only local exercise

Build the CLI as above, then run only plain HTTP against the recipe's loopback fixture:

```sh
go run ./examples/discover --hobot /tmp/hobot --transport http --json
```

This produces one plain attempt and retains captured Chromium headers. Chromium is still needed for header capture, but no TLS profile, browser attempt, solver call or solver preparation runs. Omitting `--transport` keeps the full ladder. Run browser work inside Docker, using a binary built for the container's platform

For configured proxy routes, `hobot discover <url> --transport http --proxy-limit 0` selects every responsive distinct endpoint in name order. `--proxy-limit 2` selects at most two; it does not persist to the file. Direct is appended only with configured `direct_last: true`
