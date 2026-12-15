# Command line

Install from a checkout with `go install ./cmd/hobot` or use the latest published module:

```sh
go install github.com/haspadar/hobot/cmd/hobot@latest
```

Ensure the Go binary directory is on `PATH`. Install Chromium for browser operations and URL discovery. On Linux without a display, install Xvfb and xauth. Interactive discovery shows proxy availability, captured browser headers and live attempts. Set `NO_COLOR=1` to disable color or use `--json` for scripts.

| Command | Purpose |
| --- | --- |
| `hobot serve` | Start the [HTTP service](configuration.md) on loopback |
| `hobot fetch https://example.com` | Make one direct GET and write the body to stdout |
| `hobot diagnose --url https://example.com --contains "Example Domain"` | Stop at the first successful content check |
| `hobot diagnose --plan plan.json --json` | Compare specified cases for a single authorized URL |
| `hobot diagnose --help` | Inspect available flags and defaults |

## Upgrading diagnostic settings

Move settings from `--config` or `--proxy-config` into the [diagnostic user file](../examples/diagnose/#persistent-diagnostic-routes). Set `diagnose.budget` and `request_defaults` there instead of passing `--budget`, `--timeout-ms` or `--idle-timeout-ms`. Remove `--max-attempts` and `diagnose.max_attempts`. The total time budget defaults to five minutes. An explicit plan accepts 1–256 cases.

Set `diagnose.proxy_limit` only in configuration (1–256). Remove an old value of zero for direct-only discovery. With a limit, direct access is allowed only if `direct_last` is true. Check trusted per-user settings with `hobot diagnose --print-config` before accessing a source.

URL discovery keeps the initial request GET and allows page-initiated POST requests in its browser attempt without address lists, flags or confirmation. Attempts can repeat page actions; the caller accepts this risk. Other method restrictions, child-target guards, refusal handling, cancellation and deadlines remain enabled. `--plan` remains GET/HEAD only and blocks page POST requests. Request and response content is not logged

See the [local exercise and report format](../examples/diagnose/) or the [diagnostic skill](../skills/hobot/SKILL.md).

URL discovery records `unsafe_method_blocked` and `child_target_blocked` as unsuccessful browser attempts and continues through remaining eligible routes. Browser protections remain enabled; exhaustion reports `no_match`. This does not change explicit `--plan` behavior

URL discovery accepts repeated `--contains`, `--not-contains`, `--matches` and `--not-matches` with AND semantics. Substrings are case-sensitive; regex checks use Go regexp against the body. Empty values and invalid regexes fail before requests. Content flags cannot accompany `--plan` or `--print-config`. A mismatch continues discovery and identifies the first failed condition in argument order, such as `--not-contains #2`, without its value. Progress shows `Failed --not-contains #2`; JSON adds the optional attempt field `content_check_failed`. See [combined content checks](../examples/diagnose/#combine-url-content-checks)
