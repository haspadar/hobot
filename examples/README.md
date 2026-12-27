# Choose a Hobot recipe

[Start the service](../README.md#quick-start) · [Request fields](../reference/http.md) · [Read a response](../reference/errors.md)

Run commands from the repository root. Replace `.invalid` URLs with authorized targets and adapt selectors before sending a template. For a local exercise, start with `go run ./examples/html-extraction`.

## First decision

| I have… | Use |
| --- | --- |
| Restricted or cached proxy routes | [Fetch endpoint selectors](fetch-proxies/) |
| HTTP route discovery from an application | [POST /discover](discover-http/) |
| An unknown source | [Discover all working methods](discover/) |
| A verified Operation | [Send JSON from Go](fetch-go/) |
| Saved strings or image links | [Offline capture groups](text-groups/) |
| HTML already in memory | [POST /extract](html-extraction/extract-request.json) → [expected JSON](html-extraction/expected.json) |
| An HTTP endpoint | `plain` by default, with [JSON fields](http-json/request.json) or [HTML selections](html-extraction/results.json) |
| Content rendered by JavaScript | [Browser walkthrough](../reference/browser-start.md) |
| Data returned after a click | [Wait for a matching response](ajax-capture/request.json) |

## HTTP and extraction

| Task | Start with |
| --- | --- |
| [Read fields from JSON](http-json/) | [Request](http-json/request.json) |
| [Set request headers](request-headers/) | [Request](request-headers/request.json) |
| [Chain requests with shared cookies](http-chain/) | [Request](http-chain/request.json) |
| [Select fields with CSS or XPath](html-extraction/) | `go run ./examples/html-extraction` |
| [Read ready text and JSON assignments](ready-values/) | `go run ./examples/ready-values` |
| [Download binary data](binary-download/) | [Request](binary-download/request.json) |
| [Delay the start of a request](plain-delay/) | [Request](plain-delay/request.json) |

## Chromium

| Task | Start with |
| --- | --- |
| [Read JSON embedded in the DOM](embedded-json/) | [Request](embedded-json/request.json) |
| [Capture AJAX after a click](ajax-capture/) | [Fields](ajax-capture/request.json) or [body](ajax-capture/response-body-request.json) |
| [Read the page before a slow image finishes](browser-readiness/) | `go run ./examples/browser-readiness` |
| [Wait for optional content](browser-wait/) | `go run ./examples/browser-wait` |
| [Return original response bytes](browser-bytes/) | [Request](browser-bytes/request.json) |

## Failures and retries

| Task | Start with |
| --- | --- |
| [Control retries per operation](retry-control/) | [Request](retry-control/request.json) |
| [Exercise a bounded retry policy](retry-policy/) | `go run ./examples/retry-policy` |
| [Honor Retry-After on selected 5xx responses](retry-after-5xx/) | `go run ./examples/retry-after-5xx` |
| [Handle a read-only POST or a navigation failure](explicit-retry/) | `go run ./examples/explicit-retry` |
| [Retry initial navigation only](browser-navigation-retry/) | [Request](browser-navigation-retry/request.json) |
| [Allow retries across known redirects](redirect-retries/) | [Request](redirect-retries/request.json) |
| [Recognize an interrupted refusal](incomplete-refusal/) | `go run ./examples/incomplete-refusal --hobot /tmp/hobot` |

## Configuration

Build the local fixture binary with `go build -o /tmp/hobot ./cmd/hobot` for recipes that take a binary path.

| Task | Start with |
| --- | --- |
| [Override service defaults](configuration/) | [Partial config](configuration/override.json) |
| [Configure the host circuit](host-circuit/) | [Partial config](host-circuit/override.json) |
| [Choose a named route](proxy-routing/) | [Plain](proxy-routing/plain-request.json) or [browser](proxy-routing/request.json) |
| [Use a configured solver](cloudflare/) | [Request](cloudflare/request.json) |
