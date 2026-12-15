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

Discovery runs plain, TLS fingerprint, each configured Cloudflare solver, then browser, even after success or refusal. The default foreground interactive terminal uses a tview tree: independently click Proxies, Headers, Attempts or any attempt to expand it. Visible ▶/▼ markers show state. Wheel and arrows scroll, Enter toggles the focused block, and `d` toggles safe details together. Progress preserves expansion and focus; new attempts follow automatically until you navigate manually. Wide screens align method, verdict and elapsed time; at 24 columns, compact rows put HTTP status first and shorten TLS and solver names, omitting ordinal or elapsed time when needed. `200 Matched` differs from `200 Mismatch`, `403 Forbidden`, `429 Rate limit` and `Timeout`. Unsupported routes do not count; a route that fails to connect is removed from remaining candidates. Resize is supported and `NO_COLOR` disables color

After completion the report and local replay commands remain clickable until `q` or Esc. `--auto-exit` skips this wait. Ctrl+C cancels active work and exits after cleanup; on a finished report it exits immediately. SIGTERM also restores the terminal. The permanent result, stage states and attempt verdicts are printed to normal scrollback after exit, followed by a compact command list: one complete command per line with an aligned shell comment for its original attempt number and method. The comment can be copied with the command in fish or POSIX shells. Each command appears immediately below its matching HTTP 200 attempt while discovery continues; there is no separate Commands branch. Collapsed rows hide route aliases and addresses. The completed report shows a `Full commands on exit` hint at narrow widths; press `q` or Esc to obtain complete replay commands in scrollback. Each eligible replay is saved once when its attempt finishes; resize and exit reuse its ID. The tree requires foreground interactive stdin and stdout; JSON, `-v`, `-vv`, redirected stdin or stdout, background jobs and `TERM=dumb` never start it or wait for a key

Use `-v` for the previous attempt progress format or `-vv` for full safe details and serve curl commands. Redirected default text remains the concise proxy count, matching methods and stop reason. Redirected verbosity output has no terminal controls. `--json` retains the complete self-contained report, including Operations and curl commands, without local replay records. The first success remains in top-level method and operation fields. Budget, cancellation and unsafe method stops return nonzero even after a success. Text keeps successful methods separate from the stopping reason. An exhausted series reports actual outcome counts: three timeouts without responses produce `3 attempts timed out`, while mixed failures retain separate counts. JSON retains its existing `stop_reason` and outcome codes, including `no_match` for an exhausted unsuccessful series. Plan comparison, selection and file export are removed

Discovery and header capture use headless Chromium by default without a display or visible window. Use `hobot discover <url> --headed` explicitly when you need headed behavior. Headed Linux sessions use a display or private Xvfb; headless sessions do not require X or Xvfb. Both stages use the same selected mode and capture the browser's real portable headers. Headless may expose `HeadlessChrome` in both network User-Agent and page JavaScript and can receive different source content or refusals. Hobot does not hide this identity or bypass protections. This option is independent of `hobot serve --headed` and `serve.headed`

## Replay a successful variant

Interactive default completion lists short commands for each safe matching HTTP 200 variant:

```sh
hobot fetch --replay 0123456789abcdef01234567
```

The ID is local to this user and machine. New records retain the actual headless/headed diagnostic mode; replay uses that mode. Older version 1 records preserve their original headed behavior and may require a display or Xvfb on Linux. No mode is inferred from User-Agent or current serve settings. Replay executes the saved Operation locally, including plain/TLS fingerprint/browser mode, headers, proxy and timeouts, then writes its body like ordinary fetch. It does not need `hobot serve`. Named proxies come from the trusted diagnostic configuration. Cloudflare replay selects the original named solver only if its endpoint is unchanged; missing/changed solvers and one-off `--flare-solverr` overrides cannot silently fall back to another solver

Records live under the OS user configuration directory at `hobot/replays`, with directory mode 0700 and file mode 0600. Writes are atomic and IDs contain 24 random hexadecimal characters. Records expire after seven days; subsequent saves remove stale records and temporary files. Removing that directory clears all saved replays. Insecure directories/files, missing IDs and expired records fail with a safe error. No record is created for hidden URL parameters, a mismatch, a non-200 response or a solver-owned reference. Storage failures are reported without changing the fetch verdict. Bodies, cookies, secret headers and endpoint credentials are never saved. Replay cannot be combined with a URL or fetch overrides; ordinary `hobot fetch <url>` is unchanged


Only the trusted `hobot/diagnose.json` user file overrides shipped diagnostic settings. The configuration key remains `diagnose`. Default budget is five minutes; default solvers are flaresolverr at `http://127.0.0.1:8191` and byparr at `http://127.0.0.1:8192`. No proxy limit means direct only; a positive limit (1–256) selects responsive configured proxies and direct requires `direct_last: true`

## Content conditions

Discovery accepts repeated `--contains`, `--not-contains`, `--matches` and `--not-matches` with AND semantics. Empty conditions and invalid Go regular expressions fail before requests. Content flags cannot accompany `--print-config`. Reports identify the first failed condition without its value

See the [local discovery recipe, reports and persistent routes](../examples/discover/), [configuration reference](configuration.md) and [agent skill](../skills/hobot/SKILL.md)

Example interactive rows (IDs are illustrative):

```text
▶  2/4  tls_fingerprint  200 Matched  0.1s
    #2  hobot fetch --replay 0123456789abcdef01234567
▶  3/4  cloudflare       running     0.2s
```

After exit, the complete command remains on its own copyable line:

```text
Replay commands (7 days)
hobot fetch --replay 0123456789abcdef01234567  #   2  tls_fingerprint
```
