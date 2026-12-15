# Command-line interface

Build with `go build -o hobot ./cmd/hobot`, or install the published binary

| Command | Behavior |
| --- | --- |
| `hobot serve` | Start the synchronous HTTP service |
| `hobot fetch https://example.com/` | Fetch one URL |
| `hobot fetch --replay <id>` | Replay a saved discovery variant locally |
| `hobot discover https://example.com/ --contains "Example Domain"` | Try every eligible fetch method and summarize matching methods |
| `hobot discover --help` | Inspect discovery flags |
| `hobot discover --print-config` | Inspect effective redacted user configuration |

`hobot discover <url> [options]` accepts options before or after its single address, for example `hobot discover -v https://example.com/ --contains "Example Domain"`. The compatibility forms `--url <url>` and `--url=<url>` remain supported. Do not repeat targets or mix positional and named forms. Missing, extra and invalid addresses fail before requests without printing their values. `--help` and `--print-config` work without an address. `--` ends option parsing

Discovery runs plain, TLS fingerprint, each configured Cloudflare solver, then browser, even after success or refusal. Interactive default output is colored and compact: proxy counts without aliases, header capture, then aligned numbered results for every attempt. Each row gives the eligible total, method, status/verdict and elapsed time. Unsupported routes do not count; a route that fails to connect is removed from remaining candidates. `200 Matched` differs from `200 Mismatch`, `403 Forbidden`, `429 Rate limit` and `Timeout`. The active screen fits resizing terminals and returns completed rows to normal scrollback on exit. Press `d` to show or hide safe route, phase and captured header details while running; the hint remains visible. Ctrl+C cancels and restores terminal modes; completion never waits for a key. Keyboard handling requires foreground interactive stdin and never reads a pipe. `NO_COLOR` disables color

Use `-v` for the previous attempt progress format or `-vv` for full safe details and serve curl commands. Redirected default text remains the concise proxy count, matching methods and stop reason. Redirected verbosity output has no terminal controls. `--json` retains the complete self-contained report, including Operations and curl commands, without local replay records. The first success remains in top-level method and operation fields. Budget, cancellation and unsafe method stops return nonzero even after a success. Plan comparison, selection and file export are removed

## Replay a successful variant

Interactive default completion lists short commands for each safe matching HTTP 200 variant:

```sh
hobot fetch --replay 0123456789abcdef01234567
```

The ID is local to this user and machine. Replay executes the saved Operation locally, including plain/TLS fingerprint/browser mode, headers, proxy and timeouts, then writes its body like ordinary fetch. It does not need `hobot serve`. Named proxies come from the trusted diagnostic configuration. Cloudflare replay selects the original named solver only if its endpoint is unchanged; missing/changed solvers and one-off `--flare-solverr` overrides cannot silently fall back to another solver

Records live under the OS user configuration directory at `hobot/replays`, with directory mode 0700 and file mode 0600. Writes are atomic and IDs contain 24 random hexadecimal characters. Records expire after seven days; subsequent saves remove stale records and temporary files. Removing that directory clears all saved replays. Insecure directories/files, missing IDs and expired records fail with a safe error. No record is created for hidden URL parameters, a mismatch, a non-200 response or a solver-owned reference. Storage failures are reported without changing the fetch verdict. Bodies, cookies, secret headers and endpoint credentials are never saved. Replay cannot be combined with a URL or fetch overrides; ordinary `hobot fetch <url>` is unchanged


Only the trusted `hobot/diagnose.json` user file overrides shipped diagnostic settings. The configuration key remains `diagnose`. Default budget is five minutes; default solvers are flaresolverr at `http://127.0.0.1:8191` and byparr at `http://127.0.0.1:8192`. No proxy limit means direct only; a positive limit (1–256) selects responsive configured proxies and direct requires `direct_last: true`

## Content conditions

Discovery accepts repeated `--contains`, `--not-contains`, `--matches` and `--not-matches` with AND semantics. Empty conditions and invalid Go regular expressions fail before requests. Content flags cannot accompany `--print-config`. Reports identify the first failed condition without its value

See the [local discovery recipe, reports and persistent routes](../examples/discover/), [configuration reference](configuration.md) and [agent skill](../skills/hobot/SKILL.md)
