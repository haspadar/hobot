# Configuration defaults and operation overrides

[`defaults.json`](../../internal/hobot/defaults.json) is the canonical shipped source. It is embedded in the binary; changing a checkout's file requires rebuilding. Supply one optional `--config` with only the values the administrator wants to override. Do not copy the full shipped file

```sh
go build -o /tmp/hobot ./cmd/hobot
/tmp/hobot serve --config examples/configuration/override.json --timeout-ms 4000 --print-config
go run ./examples/configuration -hobot /tmp/hobot
```

The executable starts its own native Hobot and loopback HTTP fixture, then removes its temporary files and stops the server. It verifies:

- An omitted idle limit inherits the file's limit and a silent fixture returns service HTTP 504
- An explicit `idle_timeout_ms: 0` disables that limit and returns upstream status 200

No external source is contacted and no refusal is retried. The example uses `retry: false` to isolate timeout behavior

## Scope and precedence

`discover` reads only the [per-user configuration](../discover/#persistent-diagnostic-routes). It has no flags for selecting a different file or reducing time or route limits.

| Settings | Consumers |
| --- | --- |
| `serve` | HTTP process: address, concurrency, shared host circuit, base64 size, Chromium visibility, solver settings |
| `request_defaults` | Serve and discover Operation defaults: overall `timeout_ms`, plain-only `idle_timeout_ms` |
| `diagnose` | User file only for diagnostics, including budget and proxy selection |
| `fetch` | Direct CLI GET timeout; no server routes, solver, retries, extraction or upstream idle option |
| `proxies`, `pools` | Serve routes; discovery selects named individual endpoints |

For `serve` and `fetch`, precedence is shipped file → partial `--config` → explicit flags → Operation fields for request defaults. `serve` also accepts legacy Compose variables `HOBOT_HOST_CONCURRENCY` and `HOBOT_PLAIN_BASE64_LIMIT` between the file and flags; empty variables do nothing. Unknown fields, duplicates, null and invalid types in config fail startup, including null elements and duplicate fields in objects inside arrays. Struct field names are case-insensitive; dictionary names in `proxies` and `pools` are case-sensitive. For example, `East` and `east` can name different endpoints, but two `East` entries fail validation. Legacy proxy files use the same recursive rules. Explicit flags are applied once after source selection; repeated discovery conditions preserve their order and per-flag numbering. Durations are strings such as `"30s"`. Zero and false in config and flags are explicit values and are validated for their setting

The independent `serve.plain_base64_limit` and `serve.browser_base64_limit` both default to 100 MiB. `--browser-base64-limit` overrides the browser binary output limit; ordinary DOM results retain their 4 MiB limit. See [browser byte capture and memory constraints](../browser-bytes/)

Add `proxies` and `pools` to the same override file when needed. Only `serve` accepts the legacy proxy file. The old `--proxy-config` retains its existing schema and concurrency flags; it cannot be combined with `--config`. This is a compatibility path, not a second required file

`--print-config` validates and prints the full merged configuration without starting a service, browser or HTTP request. Proxy values and the solver endpoint are replaced with `[configured]`; route names and pool membership remain visible. Sections for other commands are informational and do not imply those features run in the current command. The output is a safe report, not a loadable replacement for the private config. No remote endpoint exposes the config

## Operation semantics

| Field | Omitted | Explicit zero / false | Null |
| --- | --- | --- | --- |
| `timeout_ms` | Effective request default | Zero selects effective default, as before | Effective default, as before |
| `idle_timeout_ms` | Effective plain idle default | Zero disables idle | Effective plain idle default; shipped zero preserves historical behavior |
| `retry` | Existing eligible plain retry behavior | False disables the extra legacy retry | Rejected |
| `overall_timeout_ms`, `attempt_timeout_ms` | Existing policy behavior | Rejected | Rejected |


Mode, method, result type, retry policy and overall/attempt budgets stay in the Operation contract, not an implicit administrator profile. A caller can always supply its own supported timeout and retry requirements, including longer policy budgets. The shared circuit threshold and cooldown are administrator-owned serve settings, with no Operation override; see the [host circuit guide](../host-circuit/). Host pacing, protocol limits and validation bounds remain algorithmic constraints in code

For containers, mount your single override file read-only and pass `serve --config /config/hobot.json --addr 0.0.0.0:3030 --allow-wildcard`. The latter flags preserve the stock container binding; they take precedence over the file. The stock Compose needs no config file and keeps its existing environment overrides
