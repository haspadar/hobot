# Hobot scenarios

See [Examples](examples/) for runnable request files and recipe guidance. Send one JSON document with `Content-Type: application/json` to `POST /fetch`.

## Diagnose a new authorized source

Use [the CLI guide and local fixture](examples/diagnose/) before choosing a scenario. `hobot diagnose --plan plan.json` compares explicitly listed transports and routes, checks the expected content, and separates source status from client phase. Select a passing plain/browser case with `--select NAME --output operation.json`. A 401/403 or challenge ends the entire plan

## Apply configuration defaults

Use the [single-file configuration guide](examples/configuration/) for administrator overrides and effective request defaults. Diagnose and serve should use the same config and request-default flags. Keep profile-specific timeout and retry requirements explicit in the Operation; explicit idle zero survives diagnostic export

## Choose a source

| Data you need | Scenario |
| --- | --- |
| An HTTP response or the final response of an HTTP chain | Use `mode: "plain"` with `request` or `requests` |
| Structured fields or lists from HTML | Use `html_value` with a relative CSS schema; use `/extract` for supplied HTML |
| Values from a JSON endpoint | Use `plain` with named `json_value` results |
| Original successful browser response bytes | Use [`browser` with `body_encoding: "base64"`](examples/browser-bytes/) for one GET without steps or selection |
| Page HTML | Use `browser` with an `html` result |
| Optional content rendered after initial navigation | Add an explicit bounded [`wait` step](examples/browser-wait/); do not wait for an optional selector |
| Text that appears after a click in the current page | Use `click`, `wait_for` and a `text` result. Browser mode stays in one target: a `window.open` popup cannot be read, but a DOM modal overlay can |
| JSON stored in the page DOM | Use `browser` and `json_value` with a CSS `selector` |
| A response triggered by a click | Use `click` with `wait_for_response`, then `response_body` or `json_value` |

Use `results` to request one or more named values. For a single string in the legacy `body` field, use `result` in browser mode or omit the selection in plain mode.

## Use proxies and run operations concurrently

See [the example](examples/proxy-routing/).

## Send target request headers

See [the example](examples/request-headers/).

## Read initial HTML before a slow image finishes

Use `"wait_until":"domcontentloaded"` on a browser Operation when the required
fields are available after parsing and DOMContentLoaded handlers. Omit it or use
`"load"` for the compatible default. [The executable loopback fixture](examples/browser-readiness/)
compares both modes with an image that never completes

```json
{"mode":"browser","wait_until":"domcontentloaded","timeout_ms":40000,"request":{"url":"http://127.0.0.1:8081/card"},"result":{"type":"html"}}
```

The option selects only initial main-document readiness. For later asynchronous
fields, explicitly wait for a suitable element. Do not emulate readiness with a
short timeout or retries after commit. `attempt_timeout_ms` with `retry_policy`
ends at the selected event; the whole-operation deadline remains active during
steps and extraction. Status/headers retain document or captured-response
attribution, and 401/403/challenge remain terminal. Diagnose browser plans and
exported Operations preserve the option, while diagnostic retries stay forbidden

## Download bytes without saving an error page

See [the example](examples/binary-download/).

## Bound upstream silence independently

Use a short idle limit and a longer overall deadline for plain transfers that may take time while still making progress:

```json
{
  "mode": "plain",
  "timeout_ms": 6000,
  "idle_timeout_ms": 1000,
  "request": {"url": "https://files.example.invalid/export"}
}
```

A three-second body transfer succeeds when reads arrive less than one second apart; a silent upstream fails after the idle interval. The overall six-second deadline still caps the complete operation and any eligible retry. Explicit zero disables idle control; omission/null inherits the effective plain default (shipped zero); positive values are plain-only integers up to 300000. Check service HTTP 504 with `error` separately from an upstream HTTP status in a successful API result.

The first phase waits for complete response headers from transport entry, including connect and request transmission. Partial headers do not reset it. Body timing observes nonempty transport reads, before automatic gzip decompression with the standard HTTP transport. Redirects and each chain request restart the idle interval while keeping the overall deadline and proxy. See [phase precision and retry rules](README.md#independent-overall-and-idle-limits).

## Preserve default retry behavior

Omit both `retry` and `retry_policy` to retain one retry after 250ms for an eligible bodyless plain GET/HEAD on temporary transport failures or HTTP 502/503/504. HTTP 500 is terminal. `retry:true` is equivalent; `retry:false` returns the first outcome. Chains and browser scenarios are never replayed.

```json
{"request":{"url":"https://files.example.invalid/export"},"timeout_ms":10000}
```

## Control attempts and delay

Send one API operation; Hobot performs all upstream attempts:

```json
{
  "request":{"url":"https://files.example.invalid/export"},
  "retry_policy":{"attempts":3,"backoff_ms":500,"statuses":[500,502,503,504]},
  "attempt_timeout_ms":120000,
  "idle_timeout_ms":30000,
  "overall_timeout_ms":365000
}
```

The attempts include the first; delays are 500ms and 1000ms, capped by max_backoff_ms (default 30000). Statuses default to [502,503,504]; use [] for transport failures only. The total includes admission, attempts and delays; 361500ms covers three full 120-second attempts plus delays before overhead. The 365000ms total reserves some overhead and the separate 30-second idle timer detects upstream silence. Earlier cancellation or any shorter deadline can prevent later attempts. No extra implicit retry follows exhaustion, no exit changes during retries, and 403/challenge refusals are terminal. Retry-After remains terminal except for explicit 429 opt-in or selected 5xx with retry_after_5xx on safe plain GET/HEAD. See [field constraints and precedence](README.md#explicit-plain-retry-policy) and the [runnable local upstream fixture](examples/retry-policy/).

To opt into rate-limit retries on the same route, set `"retry_policy":{"attempts":2,"backoff_ms":500,"statuses":[429]}`. One API call can then receive 429 and recover to 200. Hobot waits for max(backoff, Retry-After), accepting delta seconds or HTTP dates. It never truncates the server pause to max_backoff_ms. A pause beyond 30 seconds or the remaining overall deadline returns the original 429. Without the header, it waits at least one second; malformed, empty or multiple values return the original 429. Cancellation interrupts the wait. Every extra attempt uses the shared host pacer, one host lease and the selected proxy. This does not enable challenge/403 retries or change other statuses with Retry-After. Run `go run ./examples/retry-policy -rate-limit` to verify the delay and recovery locally.

## Wait for Retry-After on safe plain 5xx

Use `retry_policy.retry_after_5xx:true` only for a single bodyless plain GET/HEAD
without Cloudflare. The default is false. Select the intended 5xx in `statuses`
and keep the entire retry inside one Operation, with the same proxy route and
overall deadline. The flag may combine with `redirect_hosts`; it does not permit
foreign hosts outside the allowlist. It rejects POST (including read_only_post),
browser and request chains

```json
{"request":{"url":"https://source.example.invalid/start"},"retry_policy":{"attempts":2,"backoff_ms":100,"max_backoff_ms":100,"statuses":[503],"retry_after_5xx":true,"redirect_hosts":["source.example.invalid","catalog.example.invalid"]},"attempt_timeout_ms":1000,"overall_timeout_ms":5000}
```

A single valid Retry-After integer seconds or HTTP date waits at least backoff
and the server pause, without truncation to max_backoff_ms. Malformed, empty or
multiple values, pauses beyond 30 seconds or insufficient overall budget return
the upstream response without retry. Missing headers retain ordinary selected
5xx behavior. Unselected statuses, incomplete bodies, 401/403 and challenge remain
terminal. Run the [executable local redirect → 503 → 200 fixture](examples/retry-after-5xx/)
with one API call and no external sources

## Repeat a guaranteed read-only POST

Use `retry_policy.read_only_post:true` only when the caller guarantees that the POST has no side effects and identical replay remains safe after ambiguous completion. Set `errors` explicitly to select lost-response transport failures and/or timeouts; omission selects no POST errors

```json
{"request":{"method":"POST","url":"http://127.0.0.1:8081/search","body":{"query":"pear"}},"retry_policy":{"attempts":3,"backoff_ms":100,"read_only_post":true,"errors":["transport","timeout"],"statuses":[502,503,504]},"attempt_timeout_ms":1000,"overall_timeout_ms":4000}
```

The body, header contract, route, delays and shared budget are retained. Chains, Cloudflare and `redirect_hosts` cannot combine with POST policy. All cross-origin redirects stop before forwarding, including port changes and 307/308. Without this opt-in POST is never replayed by policy. See [field defaults and the caller guarantee](README.md#explicit-read-only-post-and-failure-selection)

## Retry initial browser errors before actions

```json
{"mode":"browser","request":{"url":"http://127.0.0.1:8081/page"},"retry_policy":{"attempts":3,"backoff_ms":100,"statuses":[],"errors":["transport","timeout"]},"attempt_timeout_ms":1000,"overall_timeout_ms":4000,"steps":[{"action":"wait_for","selector":"h1"}],"result":{"type":"text","selector":"h1"}}
```

`errors` is omitted by default in browser policy, selecting no navigation errors; `[]` explicitly disables error retries. Only known temporary Chromium transport failures or pre-response timeouts qualify. A timed-out navigation must stop completely before the next attempt. Any response headers, redirect, source-document commit, aborted or ambiguous navigation, TLS/permanent DNS failure makes error retry terminal. Steps and extraction run once after successful navigation and never cause replay

For both options `statuses` still defaults to [502,503,504], attempts include the first, and existing backoff and deadline fields apply. 401/403, challenge and unselected failures remain terminal; no route or identification changes recover a refusal. Even with attempts remaining, an unsafe/ambiguous navigation or a delay/pacer beyond the remaining overall budget prevents another attempt. The [full error classes and stop rules](README.md#initial-browser-navigation-retries) define the boundary. Run both [executable loopback examples](examples/explicit-retry/); Chromium may make transparent network exchanges within one navigation, so transport regressions inject one CDP failure per Navigate

## One attempt per parallel batch item

For independent concurrent downloads, send a separate operation per item with `retry:false`:

```json
{"retry":false,"request":{"url":"https://files.example.invalid/file-a"}}
```

```json
{"retry":false,"request":{"url":"https://files.example.invalid/file-b"}}
```

The client may send these API calls concurrently; each is one upstream attempt. Alternatively set `retry_policy:{"attempts":1,"backoff_ms":500}` without `retry`. Do not put batch items in `requests`: that field is a sequential chain. Check the API HTTP code separately from the result's upstream status. See [retry control](examples/retry-control/).

## Parallel file downloads

See [the example](examples/binary-download/README.md#parallel-file-downloads).

## Fetch a page behind Cloudflare

See [the example](examples/cloudflare/).

## Read values from an HTTP JSON endpoint

See [the example](examples/http-json/).

## Read JSON embedded in a page

See [the example](examples/embedded-json/).

## Return HTML and a value from AJAX

See [the example](examples/ajax-capture/).

## Result contract

| Type | Additional fields | Value |
| --- | --- | --- |
| `html` | None | Final page HTML |
| `html_value` in either mode | `schema` | Structured value from final HTML, parsed once in Go |
| `text` | `selector` | Visible element text |
| `response_body` | `from` | Saved HTTP response body as a string |
| `json_value` in plain mode | `pointer` | Value in the final HTTP response |
| `json_value` in browser mode | `pointer` and either `selector` or `from` | Value in the element text or saved response |

`from` must match a step's `save_as`. A [JSON Pointer](https://www.rfc-editor.org/rfc/rfc6901.html) is an exact path. For example, `/items/0/price` selects the first item's price, and `""` selects the whole document. Escape `/` as `~1` and `~` as `~0` in keys.

- Send `result` or `results`. A named result object has 1–8 entries. Plain mode supports `json_value` and `html_value` entries
- Names are limited to 64 bytes; selectors and JSON Pointers to 1024 bytes. One deadline covers the steps and extraction
- A final HTTP JSON source may be up to 16 MiB. Distinct embedded JSON sources may total up to 16 MiB. Saved Ajax bodies remain limited to 4 MiB in total. Encoded result values are limited to 4 MiB in total
- An invalid request or pointer syntax returns HTTP 400. Invalid source JSON, duplicate keys, or a missing path returns a service error with the result name, without partial named values. A present JSON `null` is a valid result
- An upstream error status, block page, or response without content during initial browser navigation skips the scenario steps and retains the single-result response shape. Check the service HTTP code and the upstream `status` before reading `results`
- An interrupted plain 4xx/5xx may return `body_error.code: "incomplete_body"` with empty `body`; classify the upstream status but do not consume the body. See the [local diagnostic](examples/incomplete-refusal/)


## Check the scenarios locally

```sh
HOBOT_REQUIRE_CHROME=1 go test -count=1 -run 'TestPlainRetryOptionDelayed503|TestRetryOption|TestPlainHeadersAcrossRedirects|TestBrowserUserAgentMatchesNetworkAndPage|TestBrowserRejectsUnsupportedHeaders|TestPlainBase64|TestPlainExtractsFromLargeJSONResponse|TestBrowserExtractsJSONFromHiddenElement|TestBrowserRunsClickAndReturnsAjaxBody' ./internal/hobot
```

The tests use local pages and JSON endpoints, including documents larger than 4 MiB. Header fixtures inspect actual network headers and page JavaScript; they do not call external sites.

## Allow time for optional browser rendering

```json
{"mode":"browser","wait_until":"domcontentloaded","request":{"url":"http://127.0.0.1:8081/card"},"steps":[{"action":"wait","duration_ms":4000}],"result":{"type":"html"},"timeout_ms":40000}
```

`wait` delays the next step or extraction by 1..30000 milliseconds on the current page, without requiring an optional element to exist. It shares the overall budget, responds to cancellation and never causes scenario replay. Keep `wait_for` for required visible content. This opt-in step preserves navigation defaults, refusal handling, diagnostic export and discovery behavior. Run the [local late-section and empty-page fixture](examples/browser-wait/) to verify the contract

## Delay before plain HTTP

Use the [plain delay recipe](examples/plain-delay/) for cancellable `delay_before_ms` before a whole operation. Submit separate serial operations for a delay before each media fetch; chains and retry attempts do not add another pause. The example runs library, HTTP and CLI calls entirely on loopback

## Extract structured HTML without returning the source again

Use the [complete schema contract](README.md#structured-html-extraction) and [executable mixed CSS/XPath recipe](examples/html-extraction/) with its [offline request](examples/html-extraction/extract-request.json) and [expected response](examples/html-extraction/expected.json). Plain fetch and final browser DOM after `steps` use identical Go extraction semantics

```json
{"request":{"url":"http://127.0.0.1:8081/products"},"results":{"products":{"type":"html_value","schema":{"selector":".product","all":true,"type":"object","fields":{"name":{"selector":"h2"},"price":{"selector":".price","type":"int"},"url":{"selector":"a","type":"attr","attribute":"href"},"photo":{"selector":"img","type":"attr","attribute":"src"}}}}}}
```

For browser rendering, add `"mode":"browser"` and appropriate `steps` to that operation. For existing HTML, call `POST /extract` with `{"html":"...","results":{...same named selections...}}`; omit request, mode and steps entirely. Do not fetch a URL just to process a supplied document

- Use `all:true` for sets and `type:"object"` plus `fields` for records; each field selector is relative to its record
- Omit a selector to read the current record itself, for example its `href` attribute
- Missing optional single values are null, absent sets are [], present empty strings remain empty; `required:true` turns absence into an error
- `int` is strict signed decimal int64; remove donor-specific units or normalize prices in the caller, outside Hobot
- URLs and attributes stay literal; the extractor never follows links, loads images or runs script content
- Do not use pseudo-classes or CSS escapes; use class, ID, type, attribute selectors, combinators and comma groups within the documented bounds
- `html_value` is named-only, without `pointer`, `from` or a selection-level selector; put selectors inside schema
- Structured-only success omits body; inspect `results`, and check service HTTP code and upstream status before reading fetched values
- Offline success contains only results; bad input/schema is 400, oversized source/request is 413, extraction failure is 422, capacity refusal is 503
- One invalid required field or integer aborts every named result; do not consume partial values

## Select HTML by labels or sibling relationships with XPath

Use `xpath` at the schema level as an alternative to CSS `selector`; mix them across fields. The [XPath contract and restrictions](README.md#xpath-element-selection) apply equally to offline, plain and browser extraction

```json
{"html":"<article><h3>Introduction</h3><div>Hello</div></article>","results":{"intro":{"type":"html_value","schema":{"xpath":"//h3[normalize-space(.)=\"Introduction\"]/following-sibling::div[1]","required":true}}}}
```

POST this JSON to `/extract`; expect `{"results":{"intro":"Hello"}}`. For `/fetch`, replace `html` with `request:{"url":"http://127.0.0.1:8081/page"}` and keep results unchanged; add `mode:"browser"` only for rendering. Use the [executable synthetic CSS+XPath example](examples/html-extraction/) to check all three interfaces locally

- Nested XPath paths operate inside the current record; `..` can find a label's containing row but cannot leave the record
- Use `type:"attr",attribute:"href"` or `type:"int"` after selecting elements
- Keep XPath within 256 bytes and the documented function/axis subset; do not send unions, namespace queries, scalar outer expressions, `following` or `preceding` axes
- Reverse axes cannot combine with `position()` or `last()`; numeric sibling predicates such as `[1]` are supported
- `normalize-space()` uses Unicode whitespace in this engine; do not rely on exact XPath 1.0 NBSP behavior
- No schema evaluates code or loads external resources; donor-specific normalization remains in the caller
