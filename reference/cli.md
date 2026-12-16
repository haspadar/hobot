# Command-line interface

Build with `go build -o hobot ./cmd/hobot`, or install the published binary

| Command | Behavior |
| --- | --- |
| `hobot serve` | Start the synchronous HTTP service |
| `hobot fetch https://example.com/` | Fetch one URL |
| `hobot discover https://example.com/ --contains "Example Domain"` | Try every eligible fetch method and summarize matching methods |
| `hobot discover --help` | Inspect discovery flags |
| `hobot discover --print-config` | Inspect effective redacted user configuration |

`hobot discover <url> [options]` accepts options before or after its single address, for example `hobot discover -v https://example.com/ --contains "Example Domain"`. The compatibility forms `--url <url>` and `--url=<url>` remain supported. Do not repeat targets or mix positional and named forms. Missing, extra and invalid addresses fail before requests without printing their values. `--help` and `--print-config` work without an address. `--` ends option parsing

Discovery runs plain, TLS fingerprint, each configured Cloudflare solver, then browser, even after success or refusal. The default foreground interactive terminal uses a tview tree: independently click Proxies, Headers, Attempts or any attempt to expand it. Visible ▶/▼ markers show state. Wheel and arrows scroll, Enter toggles the focused block, and `d` toggles safe details together. Progress preserves expansion and focus; new attempts follow automatically until you navigate manually. Wide screens align method, verdict and elapsed time; at 24 columns, compact rows put HTTP status first and shorten TLS and solver names, omitting ordinal or elapsed time when needed. `200 Matched` differs from `200 Mismatch`, `403 Forbidden`, `429 Rate limit` and `Timeout`. Unsupported routes do not count; a route that fails to connect is removed from remaining candidates. Resize is supported and `NO_COLOR` disables color

After completion the report remains until `q` or Esc. `--auto-exit` skips this wait. Ctrl+C and SIGTERM restore the terminal. Select a safe matching HTTP 200 attempt and press `c` to copy its service curl command or `j` for compact Operation JSON using terminal clipboard support. Enter reveals wrapped curl and formatted JSON. Clipboard writes require an explicit key. Narrow screens retain status with a footer hint. Exit prints a compact result and points to `--json` and `-vv`; no local records are created or removed. Collapsed rows hide route details. JSON, verbosity, redirected input/output, background jobs and `TERM=dumb` never start the tree

Use `-v` for the previous attempt progress format or `-vv` for full safe details and serve curl commands. Redirected default text remains the concise proxy count, matching methods and stop reason. Redirected verbosity output has no terminal controls. `--json` retains the complete self-contained report, including Operations and curl commands, without local replay records. The first success remains in top-level method and operation fields. Budget, cancellation and unsafe method stops return nonzero even after a success. Text keeps successful methods separate from the stopping reason. An exhausted series reports actual outcome counts: three timeouts without responses produce `3 attempts timed out`, while mixed failures retain separate counts. JSON retains its existing `stop_reason` and outcome codes, including `no_match` for an exhausted unsuccessful series. Plan comparison, selection and file export are removed

Discovery and header capture use headless Chromium by default without a display or visible window. Use `hobot discover <url> --headed` explicitly when you need headed behavior. Headed Linux sessions use a display or private Xvfb; headless sessions do not require X or Xvfb. Both stages use the same selected mode and capture the browser's real portable headers. Headless may expose `HeadlessChrome` in both network User-Agent and page JavaScript and can receive different source content or refusals. Hobot does not hide this identity or bypass protections. This option is independent of `hobot serve --headed` and `serve.headed`

## Use a successful variant

Submit the exported Operation to `POST /fetch` on a running service with compatible configuration. Curl and JSON come from the same safe exported Operation. Redacted URLs cannot be copied. Ordinary `hobot fetch <url>` remains a direct fetch

Only the trusted `hobot/diagnose.json` user file overrides shipped diagnostic settings. The configuration key remains `diagnose`. Default budget is five minutes; default solvers are flaresolverr at `http://127.0.0.1:8191` and byparr at `http://127.0.0.1:8192`. No proxy limit means direct only; a positive limit (1–256) selects responsive configured proxies and direct requires `direct_last: true`

## Content conditions

Discovery accepts repeated `--contains`, `--not-contains`, `--matches` and `--not-matches` with AND semantics. Empty conditions and invalid Go regular expressions fail before requests. Content flags cannot accompany `--print-config`. Reports identify the first failed condition without its value

See the [local discovery recipe, reports and persistent routes](../examples/discover/), [configuration reference](configuration.md) and [agent skill](../skills/hobot/SKILL.md)

Example interactive rows:

```text
▶  2/4   TLS profile      direct        200 Matched                0.1s  c curl · j JSON
▶  3/4   Solver           FlareSolverr  running                    0.2s
```

Interactive attempt rows separate the method (HTTP, TLS profile, Solver or Chromium) from the route (direct, proxy number, or safe solver name). Proxy numbers stay stable throughout the run, including skipped routes. Expand an attempt or Proxies to see its proxy alias; endpoints never appear in rows. Solver rows use FlareSolverr or Byparr, with numbered fallbacks for other names. Expanded details explain the method and Cloudflare solver role. Narrow terminals prioritize status and method; routes, elapsed time and c/j hints appear as space permits. The same columns remain after closing the interactive report. JSON and redirected output retain their existing contract

Cloudflare discovery reserves the shipped solver attempt timeouts and backoffs in addition to `request_defaults.timeout_ms`. The source exchange receives the full request timeout after solving. The shared discovery budget and cancellation still bound both phases. Successful replay Operations include the combined timeout capped at the service limit of 300000ms; this is a total replay budget shared by the solver, retries, backoffs and source exchange. For large request timeouts the cap can leave less source time on replay than during discovery. Ordinary methods and control fixtures keep their existing deadlines.
