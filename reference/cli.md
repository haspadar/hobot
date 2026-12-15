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

Discovery runs plain, TLS fingerprint, each configured Cloudflare solver, then browser, even after success or refusal. In an interactive terminal, default text shows one live row with elapsed time and the current proxy check (candidate count), header capture or numbered attempt and method. The row fits the current terminal width and is cleared on completion, failure or cancellation. It contains no proxy aliases or header values. Default final text shows the count of configured distinct proxy endpoints (zero in direct-only mode), matching methods and any stop reason. Use `-v` for attempt progress and outcomes; use `-vv` for full safe details and each successful replayable attempt's runnable serve command. The same levels apply when redirecting text to a file; redirected output contains no terminal controls. `--json` always retains the complete report, regardless of verbosity. The first success remains in top-level method and operation fields. Budget, cancellation and unsafe method stops return nonzero even after a success. Plan comparison, selection and file export are removed

Only the trusted `hobot/diagnose.json` user file overrides shipped diagnostic settings. The configuration key remains `diagnose`. Default budget is five minutes; default solvers are flaresolverr at `http://127.0.0.1:8191` and byparr at `http://127.0.0.1:8192`. No proxy limit means direct only; a positive limit (1–256) selects responsive configured proxies and direct requires `direct_last: true`

## Content conditions

Discovery accepts repeated `--contains`, `--not-contains`, `--matches` and `--not-matches` with AND semantics. Empty conditions and invalid Go regular expressions fail before requests. Content flags cannot accompany `--print-config`. Reports identify the first failed condition without its value

See the [local discovery recipe, reports and persistent routes](../examples/discover/), [configuration reference](configuration.md) and [agent skill](../skills/hobot/SKILL.md)
