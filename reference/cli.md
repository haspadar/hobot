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

By default (`--transport all`), discovery runs HTTP (`plain`), TLS fingerprint (`tls_fingerprint`), all configured solvers over HTTP (`cloudflare`), all configured solvers over TLS (`cloudflare_tls`, `tls_fingerprint: "chrome_154"`), headless Chromium (`browser`), then headed Chromium (`browser_headed`), even after success or refusal. Solver stages run on each eligible route, preserving configured solver order within each transport. Default Linux Docker discovery includes both browser stages on each eligible route; standalone discovery defaults to headless only. The default foreground interactive terminal uses a tview tree: independently click Proxies, Headers, Attempts or any attempt to expand it. Visible ▶/▼ markers show state. Wheel and arrows scroll, Enter toggles the focused block, and `d` toggles safe details together. Active rows refresh elapsed time even during silent waits and show actual solver attempts such as `1/3` and `2/3` with one timer across retries. Click `Skip (s)` on the left immediately below the tree or press `s` to cancel only the active row, including solver retries and backoffs; discovery records `skipped` and continues. Skip is disabled outside active rows. If a run stops early, the summary shows the number of untested candidates. Progress preserves expansion and focus; new attempts follow automatically until you navigate manually. Wide screens align method, verdict and elapsed time; at 24 columns, compact rows put HTTP status first and shorten TLS and solver names, omitting ordinal or elapsed time when needed. `200 Matched` differs from `200 Mismatch`, `403 Forbidden`, `429 Rate limit` and `Timeout`. Unsupported routes do not count; a route that fails to connect is removed from remaining candidates. Resize is supported and `NO_COLOR` disables color

Use `--transport http` to run only ordinary HTTP (`plain`) across the selected routes. It still captures ordinary Chromium headers before source requests, including the existing headed preference and fallback, so Chromium must be available. It does not prepare or call solvers, try TLS profiles or navigate a browser to the source as an attempt. The default complete ladder remains available with `--transport all`. The selection applies to redirected targets too; content checks, cancellation, budgets, skip and safe exports keep their normal behavior. Unknown transport values fail before requests

```sh
hobot discover "$URL" --transport http --proxy-limit 0 --contains 'ready'
```

Foreground interactive discovery automatically returns to the shell after completion or Ctrl+C. `--auto-exit` is accepted for compatibility. Press `s` or click Skip to skip only the current candidate, including remaining retries. After completion or Ctrl+C, the proxy and header summaries and every started attempt remain in terminal scrollback, including the cancelled row. The final JSON matches `report.operation` in the private report. It preserves the selected proxy alias, useful captured request headers, browser mode, method and required solver timeout deviations. All client exports (including clipboard, curl, report operations and templates) omit inherited `request_defaults`, including file overrides, and diagnostic `retry: false`. Replaying them inherits the receiving service's normal timeouts, idle timeout and retries; a successful diagnostic attempt does not guarantee a single source request on replay. Diagnostic attempts still use their configured limits and retry suppression. Explicit values in ordinary user operations and existing report files are unchanged. Submit it to `POST /fetch` with the same proxy and solver aliases configured. Proxy endpoints and credentials stay in the service configuration. The two-space indented JSON stays selectable in terminal scrollback. Set `NO_COLOR=1` to disable syntax colors. Any matching proxy route outranks every direct route, even when proxied Chromium competes with direct HTTP. Within each group the order is HTTP, TLS fingerprint, solvers over HTTP, solvers over TLS, headless Chromium, then headed Chromium; configured solver order is preserved within each transport. Only eligible routes are considered. If only redacted matches are available, the terminal shows a template. Replace `REPLACE_WITH_TESTED_URL` with the full tested URL before use. For a redacted match the private report stores the full settings with the placeholder in `report.operation_template` and omits `report.operation`. The last interactive run to finish, including an interrupted run, atomically replaces `/tmp/hobot.json` on Unix with the default temporary directory. A custom `TMPDIR` overrides the directory. If the short path is unavailable, discovery tries the original macOS temporary directory or the user cache and prints the actual path. The system may remove temporary files. When the CLI runs in a container, the path belongs to that container. To open it from the host, bind-mount a dedicated writable directory at the same path and set `TMPDIR` to it. This private report includes the diagnostic timeline, attempts and selected operation without curl commands. JSON, verbosity, redirected input/output, background jobs and `TERM=dumb` never start the tree or create this report

Within an active diagnostic attempt, a previously observed refusal does not block later requests that pass the existing guards. An error page can load ordinary resources in either Chromium mode, and a separate permitted HTTP request can share the same trace. Refusal classification remains sticky: later responses do not turn the attempt into a success. This adds no retries or challenge waits. Initial GET, method restrictions (including sticky unsafe state), child-target guards, cancellation and deadlines remain enforced

Browser discovery permits `OPTIONS`, including CORS preflights. Each subsequent request is checked independently. A preflight response allowing `DELETE` does not permit the browser to send it. Blocked methods still stop discovery with `unsafe_method_blocked`.

Use `-v` for the previous attempt progress format or `-vv` for full safe details and serve curl commands. Redirected default text remains the concise proxy count, matching methods and stop reason. Redirected verbosity output has no terminal controls. `--json` retains the complete self-contained report, including Operations and curl commands, without local replay records. The first success remains in top-level method and operation fields. Budget, cancellation and unsafe method stops return nonzero even after a success. Text keeps successful methods separate from the stopping reason. An exhausted series reports actual outcome counts: three timeouts without responses produce `3 attempts timed out`, while mixed failures retain separate counts. JSON retains its existing `stop_reason` and outcome codes, including `no_match` for an exhausted unsuccessful series. Plan comparison, selection and file export are removed

Ordinary discovery prefers real headed Chromium headers, using private Xvfb on Linux when needed, and falls back to native headless capture if unavailable within the deadline. Capture aborts navigation before contacting the source. Default Linux Docker discovery tries headless and headed Chromium separately on every eligible route. Headed attempts use a separate private Xvfb display; failure to start it fails that attempt without a headless fallback. The Linux image sets `HOBOT_DISCOVER_BOTH=1`. A standalone Linux installation with Xvfb can opt into both modes with the same environment variable. Without it, native browser stages default to headless. Use `hobot discover <url> --headed` for headed header capture and the headed-only browser stage, preserving the explicit headed workflow. Headless sessions do not require X or Xvfb. Browser replay operations include `browser_mode: "headless"` or `browser_mode: "headed"` so the receiving service reproduces the selected mode. Header capture uses the browser's real portable headers. Headless may expose `HeadlessChrome` in both network User-Agent and page JavaScript and can receive different source content or refusals. Hobot does not hide this identity or bypass protections. This option is independent of `hobot serve --headed` and `serve.headed`

## Managed solver dependencies

Managed solvers in native binary installations require Linux or macOS, the Docker CLI and a running local Docker daemon over a Unix socket. Other platforms and remote Docker contexts use explicit external solver endpoints. Hobot automatically prepares both configured dependencies before ordinary discovery. Native serve listens immediately and prepares its selected managed dependency on the first solver request; no separate user launch is needed. The first use may download the pinned images and can take up to three minutes within the caller deadline. Install and start Docker before using managed solvers; daemon and image failures are reported without substituting another service; plain and browser methods remain available within the remaining budget

The default discovery endpoints `http://flaresolverr.hobot.invalid` and `http://byparr.hobot.invalid` are reserved configuration aliases, not DNS services. Each resolves to its own pinned image and dynamically allocated `127.0.0.1` port. Existing ports 8191 and 8192 are never assumed. Set `HOBOT_SOLVER_NAMESPACE` consistently for CLI and service commands to isolate separate deployments under the same OS user. Containers are named per OS user, namespace and solver and carry an ownership label; a name or image collision fails closed. Hobot never stops or replaces unrelated containers. Managed containers persist between CLI runs and service restarts; Docker does not automatically restart them after a daemon restart, but the next solver use starts them

Compose and native management set FlareSolverr to `LOG_LEVEL=WARNING` because INFO logs include request bodies and proxy passwords. Apply the Compose update with `docker compose up -d flaresolverr`. Native management refuses legacy containers without the required setting. Once idle, stop and remove only the named, verified FlareSolverr container, then run `hobot solvers ensure`. Existing logs may still contain credentials. Restrict access and rotate exposed passwords. Configure external services separately

Use `hobot solvers ensure` to prepare both dependencies, `hobot solvers status` to inspect ownership and running state, and `hobot solvers stop` to stop only verified owned containers. Reuse verifies the configured image and ownership before discovering its port. Images are FlareSolverr `v3.5.0` and Byparr `3.1.1`, not interchangeable implementations. Byparr also performs its own startup GeoIP database and egress-IP lookups; a local fixture target does not make the supplier image fully offline

A successful Byparr report exports `solver: "byparr"`; the receiving service resolves that configured alias

Set `diagnose.solvers` to `[]` in the user configuration to disable solver discovery, or use `--flare-solverr ""` for a single run. Explicit HTTP endpoints bypass Docker management entirely. Serve defaults to managed FlareSolverr and starts it lazily without delaying ordinary requests; select managed Byparr with `--flare-solverr http://byparr.hobot.invalid`, or disable with `--flare-solverr ""`. This selects the existing solver transport and does not change the solving algorithm

## Compose launcher

Start the stack with `docker compose up --build -d --wait`. Run `./scripts/hobot-docker discover "$URL"` or `./scripts/hobot-docker fetch "$URL"` from the checkout. The launcher runs the CLI inside the live API container. It passes through arguments, terminal controls and redirected streams. Headed discovery uses Xvfb inside the container. Host Chromium and a host display are unnecessary. Set `HOBOT_COMPOSE_DIR` to the project directory if installing the script elsewhere. The launcher maps `solvers ensure`, `solvers status` and `solvers stop` to the project's Compose services. Use Compose to start and stop the API itself

Set `HOBOT_CONFIG` to a read-only JSON profile with inline proxies and solver service URLs and `HOBOT_PORT` to change the loopback port. The service, discovery and launcher fetch command use this profile by default. An explicit fetch `--config` path refers to the container filesystem. Use addresses reachable from the container. Loopback refers to the container itself. Recreate the service after replacing a mounted profile

To open reports directly from the host, create a private directory writable by the container user and mount it at the same absolute path. For example, add this to `compose.override.yaml` after preparing the directory. Only the report directory needs write access

```yaml
services:
  hobot:
    environment:
      HOBOT_REPORT_DIR: /tmp/hobot
    volumes:
      - /tmp/hobot:/tmp/hobot
```

The launcher then shows `/tmp/hobot/report.json` after interactive discovery. Without this mount the default path refers to the container filesystem. For portable automation, redirect `--json` on the host

The supplied Compose deployment starts both independent sidecars on its private network without publishing their ports. It mounts `docker/diagnose-compose.json` read-only under `/home/hobot/hobot/diagnose.json` and sets `XDG_CONFIG_HOME=/home/hobot`, so CLI discovery inside that container uses those same sidecars without a Docker CLI or daemon socket. A successful Byparr discovery report exports `solver: "byparr"`; the receiving service resolves that configured alias

The service uses the FlareSolverr sidecar by default; select `http://byparr:8191` explicitly to use Byparr. Stop the Compose deployment with Docker Compose; binary lifecycle commands manage only binary-owned containers

## Use a successful variant

Submit the exported Operation to `POST /fetch` on a running service with compatible configuration. Curl and JSON come from the same safe exported Operation. Redacted URLs cannot be copied. Ordinary `hobot fetch <url>` remains a direct fetch

The trusted `hobot/diagnose.json` user file overrides shipped diagnostic settings; `--proxy-limit` takes precedence for the current invocation without changing that file. The configuration key remains `diagnose`. Default budget is five minutes; default solvers are the managed FlareSolverr and Byparr aliases described above. No proxy limit means direct only; zero selects all responsive distinct proxy endpoints in sorted alias order; a positive limit (1–256) selects up to that many. Duplicate endpoints use the first sorted alias, including credential identity. Direct after proxies requires `direct_last: true`, including with zero. Negative, noninteger and greater-than-256 limits fail before requests

## Content conditions

Discovery accepts repeated `--contains`, `--not-contains`, `--matches` and `--not-matches` with AND semantics. Empty conditions and invalid Go regular expressions fail before requests. Content flags cannot accompany `--print-config`. Reports identify the first failed condition without its value

See the [local discovery recipe, reports and persistent routes](../examples/discover/), [configuration reference](configuration.md) and [agent skill](../skills/hobot/SKILL.md)

Example interactive rows:

```text
▶  2/4   TLS profile      direct        200 Matched                0.1s  j JSON
▶  3/4   Solver           FlareSolverr  running                    0.2s
```

Interactive attempt rows separate the method (`HTTP`, `TLS profile`, `HTTP + Solver`, `TLS + Solver`, `Chromium headless` or `Chromium headed`) from the route (direct, configured proxy name, safe solver name, or a proxy-plus-solver pair). Proxy names stay stable throughout the run, including skipped routes. Proxies shows a selected-proxy count excluding direct and initially shows a Selected child listing the chosen names and any appended direct route. Headers initially shows User-Agent, Accept and Accept-Language child rows; an absent header is marked `(not sent)`. Long values and route cells use a terminal-width ellipsis without breaking grapheme clusters. Press Enter on a value to expand its full safe wrapped text, or expand an attempt for its complete route. Parent blocks and value rows fold independently, preserving focus during updates and resize. Endpoints and credentials never appear in rows or expanded details. Solver rows use FlareSolverr or Byparr, with numbered fallbacks for other names. Expanded details explain the method and Cloudflare solver role. Narrow terminals prioritize status and method; routes, elapsed time and JSON hints appear as space permits. JSON and redirected output retain their existing contract

Discovery makes one solver call per row by default, with a 20-second limit. Set `diagnose.solver_attempts` to 1, 2 or 3 to control the total calls per row. Additional calls follow temporary failures with a 500 ms pause. This applies to both direct and proxied rows. Standalone service requests keep the configured solver timeout. The source exchange receives the full request timeout after solving. The shared discovery budget and cancellation still bound both phases. Successful replay Operations include the combined timeout capped at the service limit of 300000ms; this is a total replay budget shared by the solver, retries, backoffs and source exchange. For large request timeouts the cap can leave less source time on replay than during discovery. Ordinary methods and control fixtures keep their existing deadlines.

Deprecated `request.cloudflare: true` remains accepted on input and uses `serve.flare_solverr`, including the Compose FlareSolverr endpoint. Discovery exports only the selected `request.solver` alias. An explicit discovery endpoint conflicting with an existing `flag` alias is rejected; register a matching named endpoint first.

Discovery exports `direct` operations with `"proxy": ""` to preserve the tested transport. Omitting that field in `POST /fetch` enables automatic rotation when endpoints are configured. Both discovery and the service honor `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` for these requests, including redirects. Use matching environments for replay. A named proxy takes precedence. [Solver routing](proxies.md#cloudflare-bypass), TLS profiles and browser requests use their own transport rules.

### Confirmed HTTP redirects during discovery

Discovery uses the confirmed final URL of a completed HTTP redirect chain for transport search, including earlier methods tested only on the original URL. Each method, solver and route is tested at most once per URL; a method that completed the chain already counts as tested at its final URL. A refusal alone never changes the URL, and failed or looping chains do not provide a confirmed target. Target validation, redirect limits, deadlines, cancellation and credential isolation remain enforced. Client configuration is never updated automatically.

For attempts with a recorded response chain, JSON and verbose text reports include `initial_url` and `hops` (URL and HTTP status), plus `final_url` when the chain completed. Attempts without a chain omit these fields. Query strings, fragments and user information remain hidden. Successful operations and service commands use the tested final URL; a final URL requiring redaction has no command. Use only authorized GET fixtures when verifying this behavior.

When the target changes after an earlier success, older attempts remain in history with `superseded: true` and no operation or command. The selected method, top-level operation and completion hints describe the current target only.

Header capture is independent of browser stages: headless and headed navigations keep their own native network and JavaScript identities. Captured headers are reused only by plain transports, never across browser modes
