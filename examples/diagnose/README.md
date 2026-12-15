# Diagnose an authorized source

From the repository root, build the native CLI from `./cmd/hobot` (the root has no Go entry point) and run a complete example against a stable local page. Chromium must be installed. The example creates an ephemeral loopback server and adjusts the [plan](plan.json) to its port; no external source is contacted

```sh
go build -o /tmp/hobot ./cmd/hobot
go run ./examples/diagnose -hobot /tmp/hobot -output /tmp/fixture-operation.json
```

The new output file contains an ordinary `POST /fetch` Operation. Its loopback URL is illustrative: the example stops its fixture when finished. Use a new output path on each run; existing files are never overwritten

To reproduce a successful browser selection with a failed plain content check on a JavaScript-only loopback page:

```sh
go run ./examples/diagnose -hobot /tmp/hobot -javascript -json -output /tmp/js-fixture-operation.json
```

This exits 0 and reports both HTTP 200 results: plain check `fail`, browser check `pass`. The exported browser Operation retains `#ready` and has mode 0600. The same command without `-output` requests the complete plan and exits 1 because plain failed its check

For your own or explicitly authorized source, edit a copy of the plan and run:

```sh
hobot diagnose --plan plan.json
hobot diagnose --plan plan.json --json
hobot diagnose --plan plan.json --select browser-text --output operation.json
```

To discover a working method for one URL without writing a plan:

```sh
hobot diagnose --url http://127.0.0.1:8083/ --contains 'catalog' --json
```

Interactive discovery shows three steps. Only requests in the last step count as attempts.

1. Check proxies. The terminal shows how many endpoints responded, selected aliases and offline aliases. Direct-only runs skip the check
2. Capture headers. A separate Chromium profile prepares a navigation and aborts it before sending. Hobot keeps the browser User-Agent and the available Accept and Accept-Language values, then closes Chromium. If no usable browser User-Agent is available, discovery stops with `headers_unavailable` and zero attempts
3. Try plain HTTP and a TLS fingerprint with those same headers, then an optional Cloudflare pass and finally a browser fetch. Each attempt shows its method, route, phase and elapsed time. Discovery stops on the first nonempty matching 2xx response. A refusal is recorded separately from a connection failure

Install Chrome or Chromium for URL discovery. Linux without a working display also needs `xvfb-run` and `xauth`, included in the container. Preparation uses the request timeout and counts toward the overall budget. Use `NO_COLOR=1` for a monochrome terminal.

Redirected text and `--json` contain the full report without live updates. Successful reports include the selected Operation when available. URL queries and fragments are removed. Redirected text includes a replay command for an unredacted Operation. A redacted report sets `url_redacted` in JSON. For file export, use a plan with `--select` and `--output`.

URL discovery keeps the initial request GET and allows page-initiated POST requests in its browser attempt without address lists, flags or confirmation. Attempts can repeat page actions; the caller accepts this risk. Other method restrictions, child-target guards, refusal handling, cancellation and deadlines remain enabled. `--plan` remains GET/HEAD only and blocks page POST requests. Request and response content is not logged

Discovery is a first-success search through the existing fixed methods, escalating across configured routes (direct only by default, optional direct fallback with proxies). `--plan` is an explicit comparison: it runs every supplied case until a safety or resource stop, even if an earlier case passed. Use it for controlled comparisons and file export. Discovery does not mark untried methods as failed.

Illustrative redirected summaries (the successful report continues with its Operation and, when available, a replay command):

```text
1. plain | direct | source=200 | success: matching content
Method: plain
```

```text
1. plain | direct | source=200 | empty response
2. tls_fingerprint | direct | source=200 | success: matching content
Method: tls_fingerprint
```

```text
1. plain | proxy:exit-a | source=403 | source refusal or challenge
2. plain | proxy:exit-b | source=403 | source refusal or challenge
3. plain | direct | source=200 | success: matching content
Method: plain
```

`budget` means the total deadline expired; `cancelled` means caller cancellation; `no_match` means the ladder completed without success; `proxy_unavailable` means every selected proxy failed to connect and no direct route was permitted. All stopped discovery runs exit 1; a selected method exits 0.

JSON adds an `attempts` array while retaining `method`, `operation`, `stop_reason` and `url_redacted` with their existing meanings. For example, a run whose budget expired after its first attempt is:

```json
{
  "attempts": [
    {"method": "plain", "route": "direct", "source_status": 200, "outcome": "empty_body"}
  ],
  "stop_reason": "budget"
}
```

Each entry contains `method`, `route` (`direct`, `proxy:alias`, `solver-owned` or `solver:<name>`) and `outcome`. `source_status` is omitted when unknown; text says `unknown`. Routes contain no addresses. The outcome does not include raw errors, headers, selectors, checked text or response content:

| Outcome | Meaning |
| --- | --- |
| `success` | Matching non-empty 2xx content |
| `empty_body` | Successful HTTP status with empty content |
| `content_mismatch` | Non-empty 2xx content fails a `--contains`, `--not-contains`, `--matches` or `--not-matches` condition |
| `source_status` | Source status outside 2xx, without a recognized refusal |
| `error` | Local fetch failed |
| `headers_unavailable` | Chromium header capture failed or returned no usable headers; no replay occurred |
| `refusal` | Access refusal or recognized challenge; recorded and the ladder continues |
| `timeout` | Attempt, idle or total deadline reached |
| `cancelled` | Attempt cancelled |
| `unsafe_method_blocked` | Diagnostic method guard blocked this attempt; the ladder continues |
| `child_target_blocked` | Diagnostic browser target guard blocked this attempt; the ladder continues |

In URL discovery, both browser guard outcomes remain unsuccessful attempts. The guards stay enabled while discovery tries remaining eligible routes until success, budget expiry, cancellation or exhaustion (`no_match`). A blocked attempt cannot produce the selected Operation. Explicit `--plan` behavior is unchanged

Set the solvers in the trusted [diagnostic user file](#persistent-diagnostic-routes) as the `diagnose.solvers` list and discovery adds the Cloudflare pass without any flag. `--flare-solverr` overrides that list with a single endpoint for one run. Between the fingerprinted plain attempt and browser, discovery tries each configured solver in order — asking for a pass and applying its cookie and User-Agent to a direct plain GET, exactly as serve does for `cloudflare: true` — and stops at the first solved pass, recording the solver name in the attempt. The method succeeds only when that applied request returns matching nonempty 2xx content without a challenge; the solver's own reply does not prove the fetch. A refusal keeps the ladder moving to the next solver and then to browser. A successful method exports a plain Operation with `cloudflare: true`, which a serve with a configured solver can replay.

To include a FlareSolverr reference on a local fixture, supply `--flare-solverr http://127.0.0.1:8191 --control-fixture` with a loopback source. This checks the solver response on the fixture and yields a reference result without an Operation.

## Guide for agents

1. Establish authorization and the data required: HTML, original binary bytes, HTTP JSON, rendered DOM or an Ajax response. Use a local fixture while designing steps and checks
2. Start with one `plain` case. For original bytes use `body_encoding: "base64"`; checks operate on decoded bytes. For HTTP JSON use the normal named `json_value` results and JSON Pointer
3. To compare socket fingerprints for plain HTML or JSON, place a fingerprinted plain case before the browser case: reuse the same plain operation with `tls_fingerprint` (for example `chrome_154`). A source that checks only TLS/HTTP/2 fingerprints is then served without launching Chromium
4. Add a `browser` case when JavaScript or DOM extraction is still required. Reuse an explicit `step_set` for `wait_for`, `click` and GET/HEAD `wait_for_response`. Choose `text`, `html`, `response_body` or named results through the normal Operation contract
5. Add only individual comparisons you need. `header_sets` share ordinary Accept, Accept-Language and User-Agent values. Inline headers and a named set cannot be combined. A case may reference a concrete `proxy` name from the user configuration; pools and implicit environment proxies are excluded. Routes are parameters, not automatic escalation
6. Inspect source status, client status/phase, response chain and content check separately. A 200 page can be an unrelated page. `check` requires status plus `contains`, `content_type`, positive `min_bytes` or named `result` + `equals`. JSON equality is structural and preserves integer/decimal precision without expanding exponent powers. Exponents with more than 20 significant digits compare conservatively by their original numeric notation; equivalent alternative notation can fail rather than produce a false pass. `contains` and `min_bytes` check the single body; named outputs use `equals`
7. Select a case manually only after the data is correct. `--select NAME --output FILE` creates a public Operation with resolved headers/steps, explicit plain `retry:false`, and proxy by name. It stores no cookies or proxy credentials. The receiving service must configure that proxy name

Plans contain 1–256 unique named cases for the same URL. Cases run sequentially once each with a default five-minute total budget; every supplied case is compared until completion, refusal, cancellation or budget expiry. No cases or routes are generated. The plan size bounds and overall budget apply to one diagnose run and do not change serve or ordinary fetch retries. Only the user file can override `diagnose.budget` and diagnostic `request_defaults`. Use matching defaults on the server. Explicit plan operation fields still override them, and explicit idle zero is retained in exports. See the [configuration guide and local round-trip example](../configuration/). `retry_policy`, `retry:true`, request chains, bodies and `cloudflare:true` are rejected. Only GET/HEAD are allowed, and Chromium blocks other HTTP methods, including script requests and forms. Like ordinary browser mode, diagnose stays in its original page target and cannot read a `window.open` popup. It additionally requests new popup/worker/out-of-process frame targets to pause before their scripts run and attempts to close them; a detected target is reported as `child_target_blocked`, which records the detection and does not confirm the target closed or that no side effect ran. Those scenarios are intentionally unsupported by diagnose. The guard excludes only Chromium-owned `browser_ui` targets with the exact URL `chrome://omnibox-popup.top-chrome/omnibox_popup_aim.html`; other target types and URLs remain guarded, and the excluded UI is not resumed. A document refusal is reported as `refusal` and takes priority over `child_target_blocked`. A DOM modal overlay in the current page remains readable with `click`, `wait_for` and a `text` result. A GET can still have application side effects: use read-only authorized pages and fixtures

HTTP 401/403 or a detected challenge is recorded as a refusal attempt and the ladder continues to the next route or method; it does not stop discovery. Detection covers `Cf-Mitigated: challenge` and `_cf_chl_opt`; it is not a universal protection classifier. A content-check failure must be inspected rather than treated as permission to bypass access controls

## Combine URL content checks

Use repeated `--contains`, `--not-contains`, `--matches` and `--not-matches` with `--url`. All conditions must pass (AND) for every candidate method: plain, TLS fingerprint, the optional local solver reference and browser. Substrings are case-sensitive; regular expressions use Go regexp syntax and search the response body unless anchored. Go inline flags such as `(?i)` explicitly change regexp matching. Checks use the body, not response headers; base64 bodies are decoded first

```sh
hobot diagnose --url http://127.0.0.1:8083/ \
  --contains 'catalog' --contains 'Price' \
  --not-contains 'Sign in' --matches 'item-[0-9]+' \
  --not-matches '(?i)temporarily unavailable' --json
```

A mismatch records `content_mismatch` and discovery continues. The first failed condition in command-line order is identified by its flag and one-based occurrence within that flag, for example `--contains #2`. Interactive progress shows `Failed --contains #2`; text also shows `Failed --contains #2` and JSON adds `content_check_failed` to that attempt. Condition values and regex errors are never included in these labels or validation errors. The field is absent on other outcomes

Empty values and invalid regular expressions fail before network activity. These flags cannot accompany `--plan` or `--print-config`. Omitting all conditions preserves the nonempty 2xx check. Refusals, challenges and empty bodies keep their existing priority. Explicit plans retain their existing single `check.contains` contract

## Read the report

`source_status` belongs to the source, while `client_status`, `client_http_status`, `phase` and `error_kind` describe the local attempt. The HTTP-like client code is a diagnostic classification, not a call to a running Hobot API. An upstream refusal can therefore show source 403 with client classification 200 and `refusal`

A missing selector after successful navigation shows source 200, client timeout, phase `extraction` and `selector_unavailable`. Network silence shows phase `network` for plain, or `navigation` for Chromium. Steps have their own phase. The response chain includes observed main-document statuses, including redirects; a refusal is decided by the main document response alone, so a 401/403 on a subresource (image, script, stylesheet, iframe) or on a selected `response_body` does not count. Solver chains are unavailable. Durations use wall-clock milliseconds

Text and `--json` show the selected Operation configuration and transport defaults. They omit response bodies, response headers, cookies, proxy endpoints, raw error messages and URL query/fragment. The exported Operation retains the supplied public query; credential-like query keys are rejected before execution. Use only public URLs and ordinary header values in plans. The key-name filter cannot detect arbitrary secrets in a public-looking query, path, selector or allowed header: the plan author must exclude them before diagnostics and export. The file is published atomically only after a complete write, with mode 0600 and no overwrite. TLS validation stays enabled; no client impersonation or automatic UA substitution is performed. Chromium background networking, component updates and prediction features are disabled for diagnosis as a best-effort reduction, not a network sandbox; tests deny unrelated proxy CONNECT traffic. Chromium can replace navigation Accept while applying the configured value to page fetches

Without `--select`, exit 0 means every requested case ran and passed; any failed check or client fails the full plan. With `--select NAME --output FILE`, exit 0 means the complete plan ran without client failures or stops, the selected plain/browser case passed, and its Operation was exported. Ordinary content/status check mismatches in other comparisons do not fail a successful selection

Exit 1 still means an invalid plan, client failure, refusal, cancellation, exhausted budget, unsuccessful selection (missing, failed or nonportable case), or failed export. A stopped plan or client failure prevents export even if the selected case passed earlier. JSON retains every executed comparison, including failed checks; `stop_reason` distinguishes `refusal`, `cancelled` and `budget`, while client/check fields and stderr describe other failures. Errors go to stderr. No case is automatically selected by status or speed

## Optional reference curl

Add a case with `"transport":"curl"` and a plain Operation, then explicitly pass `--enable-curl`. The installed curl runs with TLS validation, its default TLS/UA/headers and supplied ordinary headers; `.curlrc` and environment proxies are disabled. The same PlainFetcher owns cookies, redirects, limits and JSON extraction. The reference rejects nonzero `idle_timeout_ms`, including an inherited default; explicitly use zero in the case to disable it. Final headers are observed before body completion, informational 1xx are skipped, HTTP/2 and HTTP/3 dump versions are normalized for parsing without changing protocol negotiation, and raw transfer framing is decoded once by the shared HTTP reader. Output is bounded by the plain binary limit plus HTTP header allowance

Curl is a comparison transport, not a portable Hobot mode. It cannot be exported as a plain Operation. Use a passing plain/browser case for export

## Optional FlareSolverr control fixture

A `"transport":"flaresolverr"` case requires both `--flare-solverr http://127.0.0.1:8191` and `--control-fixture`. Both source and solver must use literal loopback addresses or localhost. This mode is limited to a trusted local control fixture and a GET HTML Operation on the solver's own route, without supplied headers, proxy, steps, result extraction, body encoding or idle limits

One `request.get` is sent to `/v1`. The returned `solution.status`, optional headers and rendered `solution.response` are checked without requesting a pass or fetching the source again. The solver owns its browser, TLS, UA, redirects, subrequests and any internal retries; the CLI cannot enforce read-only behavior or observe those internal attempts. A loopback initial URL does not prove that the solver stayed local after a redirect or script request. Use an imitation or an isolated controlled fixture that cannot redirect or request external resources. An external final `solution.url` is rejected, but that is an after-the-fact check, not a network sandbox. Diagnose never follows that returned URL or starts an external fallback. The local deadline bounds waiting; it does not prove that the external service stopped its work

A solver may return rendered HTML rather than original bytes. Cookies and UA from its solution are neither reused nor exported. A response without a clearance cookie is valid for this control comparison, unlike Hobot's regular pass acquisition, which requires a complete clearance and UA. The solver case cannot produce a portable Operation. It never runs after a refusal from another case

## Persistent diagnostic routes

`diagnose` reads `os.UserConfigDir()/hobot/diagnose.json` automatically. On macOS this is `~/Library/Application Support/hobot/diagnose.json`; on Linux it is `$XDG_CONFIG_HOME/hobot/diagnose.json`, or `~/.config/hobot/diagnose.json`. No files are discovered in the working directory. A missing user file keeps previous behavior; unreadable or invalid configuration fails before requests. The CLI accepts no alternative config path, proxy list, budget or timeout overrides

Create a private JSON file once, referencing the existing shared proxy file by absolute path:

```json
{
  "diagnose": {
    "proxy_config": "/absolute/path/proxies.json",
    "proxy_limit": 5,
    "direct_last": true,
    "solvers": [
      {"name": "flaresolverr", "url": "http://127.0.0.1:8191"},
      {"name": "byparr", "url": "http://127.0.0.1:8192"}
    ]
  }
}
```

`diagnose.solvers` lists the FlareSolverr-compatible endpoints used by the discovery Cloudflare pass, in attempt order. When it is set, `--url` tries each solver in turn without a flag and reports the solver name; `--flare-solverr` overrides the list with a single endpoint for one run.

The referenced file uses the existing proxy configuration format (for example `{"proxies":{"exit-a":"http://127.0.0.1:8080"}}`) and is read on every invocation. It cannot be combined with inline `proxies` or `pools`. Alternatively put `proxies` directly in the user configuration and omit `diagnose.proxy_config`. Protect both files: proxy URLs may contain credentials

Then run without configuration flags:

```sh
hobot diagnose --url http://127.0.0.1:8083/ --contains 'catalog' --json
```

Set `diagnose.proxy_limit` only in the configuration file. Discovery checks distinct proxy endpoints in parallel and selects up to N responsive routes in alias order. Duplicate endpoint URLs use their first alias. Failed checks do not consume the limit. The order of completion does not change route priority. When specified, the range is 1–256; explicit zero is rejected. Omitting the field preserves direct-only discovery without automatic route selection, even with configured proxies, and keeps the field absent from `--print-config`. `direct_last` requires a positive limit and explicitly permits direct as the final route. With a positive limit and no proxies, discovery fails unless direct is permitted. Named pools are not selected

With a limit, `--url` checks up to 16 endpoints at once, allowing 750 ms each within the total budget. HTTP checks TCP, HTTPS also verifies TLS, and SOCKS5 negotiates a method without sending credentials. A successful check does not guarantee that authentication or a source request will work. Probes send no requests to the source. Explicit plans do not probe.

Text reports list unavailable aliases once. JSON uses `unavailable_proxies` when needed, separate from `attempts`. If no proxy responds, `direct_last: true` permits exactly one direct plain attempt, even if it fails. Otherwise discovery stops with `proxy_unavailable` without contacting the source. When no limit is set, ordinary direct-only discovery keeps its full method sequence.

A route change is permitted after a failed socket connection to the proxy itself, before any source response. Tunnel, TLS, source and body errors do not establish that condition. Once the source responds, the route stays fixed within that single request even for empty content, mismatches and HTTP errors; a recorded refusal then advances the ladder to the next route or method. A successful response stops discovery. The shared time budget covers all routes and methods

Proxy discovery uses the same captured headers on each plain and fingerprint route. The solver reference only runs on a direct loopback fixture. Browser cases with proxy credentials are omitted; unsupported or unknown explicit proxies fail closed. No direct request substitutes for an unsupported proxy. Reports show only attempted methods with `proxy:<alias>` (never endpoint credentials); the winning Operation retains `proxy` for reuse by a server with the same named route. `proxy_unavailable` identifies connection failures and exhaustion without a permitted direct route. Serve behavior is unchanged
