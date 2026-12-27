# Hobot

Self-hosted HTTP and Chromium for applications and AI agents

Fetch a page, extract structured data or capture a response after a click. Send one JSON request and get the result back without managing browser sessions.

[Discover](#discover) · [Quick start](#quick-start) · [Agent skill](#agent-skill) · [Recipes](examples/) · [API reference](reference/) · [OpenAPI](openapi.yaml)

## Discover

Use the [native CLI](reference/cli.md) with Chromium to check an authorized, read-only page. Choose a marker that identifies the content you need. A local Docker daemon lets Hobot automatically prepare its separate FlareSolverr and Byparr dependencies; see [managed solvers and disabling](reference/cli.md#managed-solver-dependencies). Plain and browser methods remain available when Docker is unavailable.

```sh
hobot discover https://example.com/ --contains 'Example Domain'
```

![Hobot terminal showing HTTP, TLS profile, Solver and Chromium attempts with routes, response codes and elapsed times](reference/images/discover.png)

In this local demo, proxy 1 returned 403 over HTTP and 429 with a TLS profile. Proxy 2 and the direct connection both returned matching content. Proxy numbers stay consistent within a run. Solver rows identify the configured service. Their JSON and curl preserve that choice as `request.solver`, including custom names.

Click a row or press Enter for details. Press `s` to skip the current attempt or `j` to copy eligible JSON. Discovery exits automatically and prints one preferred API operation when available, followed by the latest report path.

For example, the Byparr row exports an operation like this (the URL is illustrative):

```json
{"mode":"plain","request":{"url":"https://example.com/","solver":"byparr"},"timeout_ms":191000}
```

```sh
curl -sS http://127.0.0.1:3030/fetch \
  -H 'Content-Type: application/json' \
  -d '{"mode":"plain","request":{"url":"https://example.com/","solver":"byparr"},"timeout_ms":191000}'
```

One native or Compose service accepts both `byparr` and `flaresolverr` using its configured aliases. Without `solver`, a request uses no solver unless it explicitly opts into the deprecated `cloudflare: true` input alias. New discovery exports always use `solver`. Unknown or disabled aliases are rejected; an operation cannot supply a solver endpoint URL. See [solver configuration](reference/proxies.md#cloudflare-bypass).

### Agents and scripts

```sh
hobot discover "$URL" --contains "$MARKER" --json > report.json
```

This writes one JSON report without terminal controls or prompts. Check the exit code and `stop_reason`, then inspect `attempts[]`. For example, the first Solver row above has these fields:

```json
{"method":"cloudflare","route":"solver:flaresolverr","source_status":200,"outcome":"success"}
```

Choose a verified success with a nonempty `command` and an `operation` object. Send just that object as JSON to `POST /fetch` on a service with compatible settings. Skip redacted requests. See [the report format](examples/discover/) and [the Go client](examples/fetch-go/).

Default Linux Docker discovery tries HTTP, TLS, each solver over HTTP, each solver over TLS (`chrome_154`), headless Chromium, then headed Chromium. Solver attempts run on every eligible route; both browser modes run on every eligible route. Native discovery outside Linux defaults to headless only. `--headed` retains headed capture and the headed-only browser stage. Browser exports carry `browser_mode` (`headless` or `headed`); omitting it in an API operation preserves the service setting. See [browser modes](reference/browser.md#per-operation-browser-mode)

## Quick start

With Docker Engine 28+ and Compose v2:

```sh
git clone https://github.com/haspadar/hobot.git
cd hobot
docker compose up --build -d --wait
./scripts/hobot-docker discover https://example.com/ --contains "Example Domain"
```

The [Compose launcher](reference/cli.md#compose-launcher) runs discovery in the API container, including Chromium and a separate private Xvfb display for headed attempts. Compose includes separate FlareSolverr and Byparr sidecars with readiness checks and no published solver ports

Fetch a page with ordinary HTTP:

```sh
curl -sS http://127.0.0.1:3030/fetch \
  -H 'Content-Type: application/json' \
  -d '{"request":{"url":"https://example.com"}}'
```

```json
{"status":200,"headers":{"Content-Type":["text/html"]},"body":"<!doctype html>..."}
```

The response above is abbreviated. Check both the API status and the upstream `status`. An upstream 403 can arrive inside an HTTP 200 response.

Compose includes Chromium. Keep the unauthenticated API on loopback or a [trusted network](reference/configuration.md#network-access).

## Agent skill

Install the [Hobot skill](skills/hobot/SKILL.md) in your application to diagnose an authorized source or look up the API contract:

```sh
npx skills add haspadar/hobot --skill hobot
```

Try asking “Check which method returns the product title and save a verified request.” Diagnostics use the [native CLI](reference/cli.md). Applications call the HTTP API directly.

## Choose a recipe

| I want to… | Start here |
| --- | --- |
| Test a new source | [Discover fetch methods](examples/discover/) |
| Send a saved Operation from Go | [Go HTTP client](examples/fetch-go/) |
| Read JSON fields | [HTTP and JSON Pointer](examples/http-json/) |
| Extract groups from saved strings | [Offline string capture groups](examples/text-groups/) |
| Extract rows from HTML I already have | [Offline CSS and XPath](examples/html-extraction/) |
| Read text ranges and embedded JSON assignments | [Ready values](examples/ready-values/) |
| Keep cookies between requests | [HTTP chain](examples/http-chain/) |
| Read a JavaScript page | [First Chromium request](reference/browser-start.md) |
| Capture JSON after a click | [AJAX capture](examples/ajax-capture/) |
| Save binary data | [Download and validate](examples/binary-download/) |

[All recipes](examples/) · [Configuration](reference/configuration.md) · [Contributing](CONTRIBUTING.md)
