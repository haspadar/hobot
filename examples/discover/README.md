# Discover an authorized source

```sh
go build -o /tmp/hobot ./cmd/hobot
go run ./examples/discover -hobot /tmp/hobot -json
# In a foreground terminal, omit -json to inspect the interactive tree
go run ./examples/discover -hobot /tmp/hobot
```

The recipe starts a read-only loopback fixture and runs discovery with an isolated user configuration and solvers disabled, so it contacts only that fixture. Add `-javascript` to require browser rendering for the content check. Chromium is required; discovery defaults to headless without a display or Xvfb

## Guide for agents

```sh
hobot discover https://example.com/ --contains 'Example Domain' --json
```

Use `hobot discover <url> [options]`; options can precede or follow the URL. The legacy `--url <url>` and `--url=<url>` forms remain supported. Missing targets, extra addresses and mixing forms are rejected without printing supplied values. `--help` and `--print-config` do not require a URL

Discovery captures ordinary headers from a Chromium navigation in the selected mode (headless by default) aborted before contacting the source. It then tries every eligible route for plain, TLS fingerprint, each configured Cloudflare solver in order, and browser. It continues after success, refusal, mismatch and transport failure. Unreachable routes are skipped after a connection failure. Solvers require a direct route and browser excludes credentialed proxies. No successful method shortens the search, including when every proxy probe failed and direct_last permits direct

Success requires nonempty matching 2xx content without a challenge. Interactive default output keeps proxy counts and header capture visible, then lists every started attempt with its ordinal/eligible total, method, status and verdict, and time. Click the independent Proxies, Headers, Attempts and attempt blocks (▶/▼), use wheel or arrows to scroll and Enter to toggle focus. Progress preserves expansion and manual focus. Press `d` to expand/collapse safe details together; Ctrl+C stops the run and restores the terminal. After completion, inspect the clickable report until `q` or Esc; add `--auto-exit` to exit automatically. The same result and replay commands remain in scrollback after exit, with one full command per line followed by a shell comment naming the original attempt number and method. There is no separate Commands branch. At 24 columns, rows put HTTP status first and shorten TLS and solver names; ordinal and elapsed time may be omitted. The `Full commands on exit` hint explains how to obtain complete replay commands in scrollback with `q` or Esc. Resizing is supported and `NO_COLOR` disables color. A matching HTTP 200 response is distinct from a mismatched HTTP 200 response

Matching replayable HTTP 200 variants immediately show a numbered `hobot fetch --replay <id>` command. It applies the saved Operation locally without a service, preserving headers, TLS fingerprint, browser mode, route and request bounds. Private records under the user configuration directory (`hobot/replays`, directory 0700, files 0600) expire after seven days and stale files are removed on later saves. Delete that directory to clear them. Replay requires the original named proxy and, for Cloudflare, the same named solver and unchanged endpoint. One-off solver overrides cannot produce local replay IDs. Hidden URLs and mismatches never acquire a replay ID. This recipe's isolated configuration and source fixture are temporary and removed when it exits

Redirected default output retains only proxy count, matching methods and stop reason. Add `-v` for the previous ordered attempt progress, safe routes, source status and outcomes, or `-vv` for full safe details and runnable serve curl commands. Redirected output contains no terminal controls and redirected stdin is never captured. JSON always lists every started attempt in order and each successful replayable attempt's Operation and command (`operation` and `command` on the attempt), even with `-v` or `-vv`, without writing local records. The top-level method and operation describe the first success for compatibility. Failed attempts have no command. A completed run exits zero if any method succeeded; budget, cancellation or an unsafe method stop remains nonzero even after an earlier success. Text reports actual failure counts, so three timeouts without responses say `3 attempts timed out` rather than claiming a content mismatch; the JSON `no_match` stop code remains stable

JSON and `-vv` curl commands post to `http://127.0.0.1:3030/fetch` and require `hobot serve` with compatible named proxies and solver configuration. A Cloudflare success exports a plain Operation with `cloudflare: true`; the solver name identifies the discovery attempt, while the curl command uses the receiving service's solver configuration. Local `fetch --replay` instead uses the original named diagnostic solver

Reports omit bodies, cookies, raw errors and URL query/fragment values. A redacted URL has no replay command. Avoid secrets in URLs or ordinary headers: name filtering cannot detect arbitrary secrets

Browser requests retain refusal/challenge detection and child-target protection. Only the exact Chromium-owned `browser_ui` omnibox target is exempt. Other attached targets report `child_target_blocked`. Unsafe network methods stop discovery; page-initiated POST remains allowed in the browser attempt. A document refusal takes precedence over a child-target outcome. Use authorized read-only pages: GET and repeated browser actions can have side effects

## Combine URL content checks

```sh
hobot discover https://example.com/ \
  --contains 'Example' --not-contains 'Access denied' \
  --matches 'Domain' --not-matches 'captcha' --json
```

Repeated conditions use AND semantics. Substrings are case-sensitive; patterns use Go regexp. Empty values and invalid patterns fail before requests. The first failed condition is identified by flag and occurrence without revealing its value

## Persistent diagnostic routes

The configuration key and filename remain `diagnose` for compatibility. `discover` reads only `os.UserConfigDir()/hobot/diagnose.json`, ignoring the working directory. Missing configuration uses shipped defaults; invalid or unreadable configuration fails before requests. `--print-config` prints effective redacted settings. There are no CLI overrides for the file, budget, request timeout or proxy limit

```json
{
  "diagnose": {
    "budget": "5m",
    "solvers": [
      {"name": "flaresolverr", "url": "http://127.0.0.1:8191"},
      {"name": "byparr", "url": "http://127.0.0.1:8192"}
    ]
  }
}
```

Both solvers ship as defaults and are attempted without flags. An unavailable solver is reported and discovery continues. `--flare-solverr URL` replaces the list with one endpoint; `--flare-solverr=` disables it. Solve timeout, retry count and backoff use shipped serve defaults. The real target requires no control confirmation. `--control-fixture --flare-solverr URL` instead runs the solver-owned reference, requires loopback source and solver endpoints, and has no replayable Operation

Without `diagnose.proxy_limit`, discovery uses direct access only. Set a limit from 1 through 256 to probe distinct configured endpoints concurrently and select responsive routes in alias order. Unavailable aliases are reported in full text and JSON and do not consume the limit. `direct_last: true` requires a positive limit and permits direct after proxies. With no responsive proxy, this permission still runs the entire direct ladder. Pools are not selected

Use inline `proxies` or an absolute `diagnose.proxy_config` legacy proxy file, never both. The referenced file is read at startup. Protect these files because endpoints may contain credentials. The shared budget defaults to five minutes; request defaults use `request_defaults`. No attempt-count cap or explicit plan mode exists

For deliberate headed diagnostics, use `hobot discover <url> --headed`. Both header capture and browser attempts then use headed Chromium; Linux needs a display or Xvfb. Headless preserves its real User-Agent and page JavaScript identity and may receive different content or refusals. Browser replay retains the mode that produced its result. Serve has an independent headed setting
