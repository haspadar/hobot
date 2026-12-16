# Hobot

Self-hosted HTTP and Chromium for applications and AI agents

Fetch a page, extract structured data or capture a response after a click. Send one JSON request and get the result back without managing browser sessions.

[Quick start](#quick-start) · [Agent skill](#agent-skill) · [Recipes](examples/) · [API reference](reference/) · [OpenAPI](openapi.yaml)

## Quick start

With Docker Engine 28+ and Compose v2:

```sh
git clone https://github.com/haspadar/hobot.git
cd hobot
docker compose up --build -d
```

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
| Extract rows from HTML I already have | [Offline CSS and XPath](examples/html-extraction/) |
| Keep cookies between requests | [HTTP chain](examples/http-chain/) |
| Read a JavaScript page | [First Chromium request](reference/browser-start.md) |
| Capture JSON after a click | [AJAX capture](examples/ajax-capture/) |
| Save binary data | [Download and validate](examples/binary-download/) |

[All recipes](examples/) · [Configuration](reference/configuration.md) · [Contributing](CONTRIBUTING.md)
