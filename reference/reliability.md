# Timeouts, concurrency and retries

[Reference](README.md) · [Recipes](../examples/)

## Independent overall and idle limits

For plain operations, opt in to an upstream inactivity limit separately from the overall deadline:

```json
{
  "mode": "plain",
  "timeout_ms": 6000,
  "idle_timeout_ms": 1000,
  "request": {"url": "https://example.invalid/export"}
}
```

This allows a transfer lasting more than one second while body reads keep making progress, but stops a silent upstream after one second. `timeout_ms` still caps the entire operation, including admission, solving, chains and retries. Active `discover` has a separate
[cold diagnostic budget](proxies.md#discover-and-cache-fetch-routes), while delay
is deducted from the normal fetch budget. `idle_timeout_ms` is an integer from 0 to 300000; explicit zero disables it; omission/null uses the effective plain default (shipped zero). Positive values require plain mode; invalid values return HTTP 400. A server override can enable idle by default; callers can still explicitly send zero to disable it. Browser mode does not inherit the plain idle default.

Each outgoing HTTP exchange starts its idle timer at transport entry, including connection setup and sending the request, until complete final response headers arrive. Partial header bytes and interim responses do not reset this phase: this is a complete-header wait limit, not a byte-accurate header inactivity detector. After headers, each nonempty body read resets the timer. With both the standard and TLS fingerprint transports, automatic gzip progress is observed on compressed body reads before decompression; caller-supplied content encodings keep their usual transport-specific behavior: the standard transport leaves manually negotiated bodies encoded, while the fingerprint transport retains fhttp decoding (gzip, deflate, br and zstd), including explicit Accept-Encoding. Fingerprint automatic negotiation retains the same four encodings. Transport buffering and HTTP framing mean this is read-progress timing, not packet timing.

Redirects and chain requests each get a fresh idle interval, using the same operation deadline and selected proxy. Admission pacing and solver work are outside the idle timer. Cancellation still interrupts the operation. Exhausted idle failures return service HTTP 504 with an `error` containing `upstream idle timeout`, without a partial result. They qualify as temporary network failures under the existing bounded retry policy; they do not enable retries for chains or writes. A completed upstream HTTP status, including 403 or 504, remains a normal result and is separate from service timeout errors.

## Host limits and temporary failures

The service shares a per-host operation limit between plain HTTP and Chromium. It allows up to 20 concurrent operations by default, configurable with `serve --host-concurrency <positive-integer>`, and spaces operation starts by 250 ms. The limit covers hosts listed in `request` or `requests`. Each chain reserves its listed hosts for the full operation. Without redirect_hosts, redirect targets and browser subresources do not acquire their own host slots. Explicit allowlisted plain retries admit each actual host as described below.

Plain operations accept the optional top-level boolean `retry`. Omission or `true` preserves the existing retry policy; `false` skips only the additional retryFetcher attempt. Null and non-boolean values return API HTTP 400. Browser mode rejects an explicit `retry` (including `true`); plain chains accept it but are never replayed. A single entry in `requests` retains the same eligibility as `request`. This option does not change host admission, pacing, breakers, providers, Chromium or solver retries, 429/Retry-After handling, or route affinity, and never switches proxies. Completed HTTP 403 responses and any `Cf-Mitigated` header (including empty or repeated values) are not automatically retried. The response retains the upstream `status`, headers and existing response format (including base64 and the single-result fallback for upstream refusals with named selections); upstream 503 still returns API HTTP 200. See the [runnable example](../examples/retry-control/).

Plain HTTP retries a single bodyless GET or HEAD once after 250 ms on a temporary network failure or upstream 502, 503, or 504. The same operation deadline applies to both attempts. Any presence of `Retry-After` or `Cf-Mitigated`, including empty or repeated values, prevents this retry. Request chains, browser scenarios without an explicit navigation policy, and responses from a different host are never replayed.

The legacy rule retains one exception: after headers for HTTP 403, an idle timeout while reading the body can trigger the same single safe-read retry if no terminal header is present. The body was not completed; an interrupted body with unexpected EOF or connection reset does not gain that retry. An explicit `retry_policy` treats an unselected HTTP 403 as terminal even on an idle timeout. `retry: false` also disables this legacy exception

By default, three consecutive temporary failures attributed to the requested host in single-request operations without browser steps open the circuit for that host and selected outbound route for 30 seconds. Counting occurs once after operation retries, not once per attempt. After the pause, one operation can probe recovery. A chain updates each recovering host from the last attributable outcome in that chain. A saturated host or open circuit returns service HTTP 503 with an `error` field. The operation reaching the threshold retains its result; upstream 503 still returns API HTTP 200 with `status: 503`

The administrator can set `serve.host_failure_threshold` (integer 1..100) and `serve.host_failure_cooldown` (duration 1ms..30m) in the single partial `--config`, or override them with `--host-failure-threshold` and `--host-failure-cooldown`. Shipped values remain 3 and `"30s"`; zero/off is invalid. The cooldown controls both idle streak expiry and the recovery pause. The policy is fixed for the process and shared across callers; no Operation override or caller scope exists. Existing temporary-network and ordinary 502/503/504 classification, terminal 401/403/challenge handling, pacing, capacity and route identity remain unchanged

This is a server safety guard. A donor phase/run budget remains the caller's orchestration responsibility: a threshold of five prevents the earlier three-failure cutoff in an isolated run, but does not reproduce donor-instance state, its lifetime or its error classes. Keep individual request retry requirements in Operation. See the [local fixture example and integration boundaries](../examples/host-circuit/)

## Explicit plain retry policy

Hobot executes the complete retry loop. Send one operation with one bodyless GET or HEAD; the client supplies parameters and receives its final outcome. Policies on POST, other methods, request chains or Cloudflare solving return HTTP 400. Browser GET operations accept the same policy for initial navigation only, as described below. A single-entry `requests` array is eligible too.

| Field | Values and default | Scope |
| --- | --- | --- |
| `retry` | Boolean; omission/true retains one legacy retry, false returns the first outcome | Mutually exclusive with `retry_policy` |
| `retry_policy.attempts` | Required integer 1..10, includes the first attempt | Replaces the legacy retry count |
| `retry_policy.backoff_ms` | Required integer 1..30000 | First retry delay |
| `retry_policy.max_backoff_ms` | Integer backoff_ms..30000; default 30000 | Ceiling on doubled delays, no jitter |
| `retry_policy.retry_after_5xx` | Boolean, default false; true requires one bodyless plain GET/HEAD without Cloudflare | Enables bounded Retry-After waiting only for selected 5xx, including allowlisted redirects |
| `retry_policy.redirect_hosts` | Optional nonempty unique list of exact hostnames including the initial host | Opts safe plain reads into allowlisted redirect retries |
| `retry_policy.statuses` | Unique array of HTTP 429 or 500..599; default [502,503,504] | Explicit [500] enables HTTP 500; [429] enables bounded rate-limit waiting; [] disables status retries (error selection below remains independent) |
| `timeout_ms` | Existing integer 1..300000; omission/zero selects the effective request default (shipped 10000) | Overall operation deadline, including all retries |
| `overall_timeout_ms` | Integer 1..1800000; policy required | Explicit larger/smaller overall budget; conflicts with any explicit timeout_ms |
| `attempt_timeout_ms` | Integer 1..300000; policy required; omitted means no separate attempt timer | Caps each attempt, including headers and body, inside the overall deadline |
| `idle_timeout_ms` | Existing integer 0..300000; effective plain default (shipped 0) | Transport-entry to complete headers, then nonempty body reads; resets per exchange |

Precedence: the caller's cancellation always stops work; the overall deadline bounds admission, all attempts and backoff. Within an attempt the earliest of overall, attempt and idle expiry wins. The policy replaces the implicit retry; omission of the policy preserves `retry` behavior. `overall_timeout_ms` selects the overall deadline only when supplied, without redefining `timeout_ms` or relaxing its limit. New policy/budget fields reject null, wrong types, unknown fields and conflicting options; attempts/backoff_ms are required even when attempts is 1. New budget fields reject zero. Short totals and attempt limits greater than the total are accepted deliberately: the overall deadline still wins.

```json
{
  "request": {"url": "https://files.example.invalid/export"},
  "retry_policy": {"attempts": 3, "backoff_ms": 500, "statuses": [500, 502, 503, 504]},
  "overall_timeout_ms": 365000,
  "attempt_timeout_ms": 120000,
  "idle_timeout_ms": 30000
}
```

Three full 120-second attempts and 500/1000ms delays need 361500ms before admission and processing overhead. Reserve that overhead explicitly, as in the 365000ms example; the former 300000ms total cannot hold that schedule. The server extends the response write deadline for this operation only, with a five-second response margin. The 30-minute overall ceiling bounds opt-in operations; proxy/client HTTP timeouts must also allow the chosen budget.

By default on plain GET/HEAD, a policy retries configured 5xx and temporary transport failures (including attempt/idle timeouts, premature EOF, reset, refusal and temporary DNS errors). Explicit `errors` can narrow or disable those failures. HTTP 429 requires explicit inclusion in `statuses`; omission and legacy `retry` never retry it. Completed 403, unlisted statuses, Cf-Mitigated, errors after a terminal HTTP refusal, and failures on a different redirected host without redirect_hosts remain terminal. Retry-After prevents replay except for opted-in 429 or selected 5xx with the safe-read retry_after_5xx option below. No proxy rotation, challenge replay or browser scenario replay is added. POST requires the separate guarantee below.

For opted-in 429, Hobot waits for the greater of exponential backoff and Retry-After: a nonnegative integer in seconds or an HTTP date. A past date or zero still respects backoff and host pacing. `max_backoff_ms` caps only exponential backoff: it never shortens a server-requested pause. If the pause exceeds the fixed local limit of 30 seconds or cannot fit the remaining overall deadline, Hobot returns the original 429 with its headers and body. Missing Retry-After uses at least one second; malformed, empty or multiple Retry-After values fail closed with the original 429. Cancellation interrupts waiting. Attempt timeouts cover attempts, while the overall deadline covers admission, waiting and attempts.

One route, retained host leases and a shared attempt count cover the entire operation. Without redirect_hosts, the operation retains its original single host lease. Policies explicitly including 429 also pass every additional attempt through the shared per-host pacer; they retain the slot throughout waiting. Existing policies without 429 or redirect_hosts retain their pacing and circuit accounting. Exhaustion returns the last outcome without an extra implicit retry. Run `go run ./examples/retry-policy -rate-limit` against a native local server for a single API call that receives 429, waits at least one second, then recovers to 200.

Delays are `min(backoff_ms * 2^retry_index, max_backoff_ms)`. If a next delay cannot fit before the overall deadline, Hobot returns the last outcome immediately. Cancellation/overall expiry during a running attempt or a scheduled delay returns a service error. Count exhaustion returns the final upstream response (API 200 with its `status`, headers and existing body/result format), or the final transport error (API 502; timeouts 504), with no extra implicit attempt. See the [runnable local 500/500/200 example](../examples/retry-policy/).

## Explicit Retry-After waiting on 5xx

Set `retry_policy.retry_after_5xx: true` for one safe bodyless plain GET/HEAD to
retry selected 500..599 responses that carry Retry-After. The boolean defaults
to false; omission/false preserve existing behavior. Null, incorrect types and
true on browser, POST (even read_only_post), chains or Cloudflare are rejected.
`statuses` remains independent and defaults to [502,503,504]; the flag does not
select extra codes. It may combine with `redirect_hosts` and retains every
redirect and origin-isolation restriction

Exactly one valid Retry-After value accepts nonnegative integer seconds or an
HTTP date. Hobot waits for max(exponential backoff, server pause); max_backoff_ms
never shortens the server pause. Zero or a past date still respects backoff.
Empty, malformed or repeated values, a pause above the fixed 30-second limit,
or a delay that cannot fit the remaining overall deadline return the original
upstream status, headers and body. Missing Retry-After retains ordinary selected
5xx behavior. A response body error, 401/403, an unselected status or any
Cf-Mitigated header remains terminal for this opt-in

One operation retains its original URL, selected route, attempt count and
overall budget. Cancellation interrupts waiting. Attempt deadlines cover
attempts; the overall deadline covers admission, waiting and all attempts.
Use the [executable loopback redirect → 503 → 200 recipe](../examples/retry-after-5xx/)
for the exact API contract and agent instructions

## Explicit read-only POST and failure selection

Extend the existing per-operation `retry_policy`; no server configuration or client retry loop is needed. The public [agent recipe catalog](../examples/) links the [two executable loopback examples](../examples/explicit-retry/)

| Field inside `retry_policy` | Meaning and default |
| --- | --- |
| `read_only_post` | Boolean, default `false`; `true` requires exactly one plain POST, without Cloudflare or `redirect_hosts` |
| `errors` | Unique strings `"transport"` and/or `"timeout"`; `[]` retries no errors. Omitted on existing plain GET/HEAD preserves their existing error classes; omitted on POST or browser retries no errors |

Explicit null, unknown classes, duplicates and incorrect types return API HTTP 400. Explicit empty `errors` survives policy serialization. Discovery uses one fetch per method and does not execute operation retry policies. `statuses` independently retains its existing default `[502,503,504]` and accepts unique 429 or 500..599 codes; `[]` disables status retries. `attempts`, `backoff_ms`, `max_backoff_ms`, `attempt_timeout_ms`, `overall_timeout_ms` and `idle_timeout_ms` keep their existing bounds and defaults

For POST, the caller's `read_only_post:true` guarantee means the endpoint only reads data and has no externally visible side effects, and repeating the identical operation is safe even if the server completed the previous request but its response was lost. This is a semantic guarantee the service cannot verify; an idempotency key or a potentially idempotent write is insufficient. If completion is ambiguous, Hobot retries only a selected error class under this explicit guarantee. Without it POST never gains policy replay, and chains and other write methods remain ineligible

```json
{
  "request": {
    "method": "POST", "url": "http://127.0.0.1:8081/search",
    "headers": {"Content-Type":"application/json"}, "body":{"query":"pear"}
  },
  "retry_policy": {
    "attempts":3, "backoff_ms":100, "read_only_post":true,
    "errors":["transport","timeout"], "statuses":[502,503,504]
  },
  "attempt_timeout_ms":1000, "overall_timeout_ms":4000
}
```

Plain `transport` selects premature EOF, unexpected EOF, connection reset/refusal and temporary DNS errors; `timeout` selects attempt/idle/transport timeouts. Parent cancellation and overall expiry are always terminal. Unselected errors and statuses, 401/403, any `Cf-Mitigated` header and existing Retry-After exclusions are terminal. A transport error while reading a terminal HTTP response cannot turn that response into a retry

Every POST attempt starts with the original body bytes and supplied header contract, the same route and identity, and the same overall budget. With the standard Go transport, opted-in POST uses fresh HTTP/1 connections to prevent hidden connection/HTTP2 retries from exceeding policy attempts; same-origin redirect behavior is retained. All cross-origin redirects stop at the redirect response before forwarding, including 301/302/303/307/308, scheme or port changes, and bodyless POST. Headers are never transferred to another origin to recover a failure

## Initial browser navigation retries

Browser operations may opt into the same `retry_policy` for an initial GET URL
that is safe to repeat. The loop ends at successful navigation, before any steps.
Completed initial HTTP responses selected by `statuses` may retry. Navigation
errors and timeouts remain terminal unless `errors` explicitly selects their class,
subject to the pre-response safety rules below. Clicks, later navigations, captured responses,
steps and extraction never cause replay. Exhaustion returns the last initial
document's status, headers and HTML without executing steps. Omission preserves
one navigation except for [default ordinary 403 recovery](proxies.md#default-forbidden-recovery), and the boolean `retry` remains plain-only.

`attempt_timeout_ms` caps each initial navigation, including its selected readiness event; it
does not cap later steps or extraction. `overall_timeout_ms` covers startup,
admission, all navigations, waiting, steps and extraction. Attempts retain one
isolated browser context, cookies and proxy, and each additional navigation passes
the shared host pacer. The existing policy bounds and refusal guards apply:
foreign redirected hosts, 403 and any Cf-Mitigated header remain terminal;
Retry-After prevents 5xx replay, while explicitly selected 429 uses the bounded
waiting rules above. See the [generic request and regression command](../examples/browser-navigation-retry/).

Browser error selection uses the same `errors` field, for example:

```json
{
  "mode":"browser", "request":{"url":"http://127.0.0.1:8081/page"},
  "retry_policy":{"attempts":3,"backoff_ms":100,"statuses":[],"errors":["transport","timeout"]},
  "attempt_timeout_ms":1000,"overall_timeout_ms":4000,
  "steps":[{"action":"wait_for","selector":"h1"}],
  "result":{"type":"text","selector":"h1"}
}
```

Browser `transport` allows only Chromium `ERR_CONNECTION_RESET`, `ERR_CONNECTION_CLOSED`, `ERR_CONNECTION_REFUSED` and `ERR_EMPTY_RESPONSE`. Browser `timeout` allows attempt expiry, `ERR_TIMED_OUT` and `ERR_CONNECTION_TIMED_OUT`. Only an initial GET with no document response, redirect, document commit or same-document transition qualifies. A Chromium internal error document is not a successful source-document commit. A known network failure must have a matching terminal network event; a timed-out navigation must additionally acknowledge StopLoading before retry. No outstanding document request is allowed to overlap the next attempt

Aborted or otherwise ambiguous navigation, TLS/certificate errors, permanent DNS failures, redirect failures, and timeouts after headers/commit are terminal even with `errors` selected. Once any initial HTTP response was returned, subsequent navigation errors are terminal. Startup failures, steps, captured AJAX responses, later navigation and extraction never qualify. A retry may therefore not happen despite remaining attempts: safety cannot be established, the stop cannot be confirmed, the backoff/pacing cannot fit, or the overall deadline/cancellation intervenes. Attempt counts bound Hobot navigation commands, not Chromium's internal transparent network exchanges; the local transport regression injects one deterministic CDP failure per navigation. Explicit policy retries do not change the route, headers, identity or browser settings

## Allowlisted redirect retries

For one safe bodyless plain GET or HEAD, `retry_policy.redirect_hosts` may list
all exact hostnames in the redirect chain, including the initial host. Omission
preserves the existing foreign-host retry exclusion. Entries cannot contain
schemes, paths, ports, credentials or wildcards; empty/null lists and duplicate
normalized names are rejected. Only HTTP(S) targets without URL credentials are
eligible. A redirect to a hostname outside the list returns the redirect response
without contacting its target. Browser mode, writes, request chains and
Cloudflare solving reject this option.

The retry loop replays the original safe chain, preserving path and query, one
proxy, one attempt count and the existing deadlines. Every HTTP hop passes the
actual host's shared capacity, pacing and circuit policy. Visited hosts keep
slots until the operation ends; unvisited allowlist entries reserve none. A
return to a host reuses its lease. Saturated admission fails immediately, so
opposite chains do not wait for each other's slots. Cancellation releases all
slots. Only the actual host's outcome affects its circuit.

Caller headers and Host overrides are stripped on origin changes, and cookies
are partitioned by scheme, hostname and effective port across attempts. No
source credentials reach another origin, including sibling-domain cookies.
403 and any Cf-Mitigated response remain terminal. Explicit 429 selection and
Retry-After retain their existing bounds; Retry-After on selected 5xx requires the explicit retry_after_5xx option above.
See the [generic request and local regressions](../examples/redirect-retries/).

## Capability and failure boundaries

A requested Cloudflare pass requires a configured solver, including plain chains and TLS fingerprint requests. The whole operation is checked before any target request; missing solver, browser, fingerprint or selected route capability returns API HTTP 400. Omit Cloudflare only when a pass is not required. Runtime solver saturation returns service HTTP 503; it never falls back to a plain request

CLI fetch and HTTP fetch failures use stable reasons such as `upstream idle timeout`, `operation deadline exceeded`, `connection refused`, `response exceeds N bytes` or `solver returned invalid JSON`. Request URLs, query values, credentials and arbitrary solver/transport diagnostic text are omitted. Internal errors preserve wrapped causes for `errors.Is` and `errors.As`. Upstream status, headers and body in successful API results remain upstream data; callers should choose their own logging policy for that data

Solver responses require exactly one JSON document and actual EOF, allowing trailing whitespace, within 16 MiB. Additional documents, junk, oversized trailing whitespace, malformed JSON and invalid passes fail closed. HTTP status and fixed solver reasons remain visible; arbitrary solver messages are not returned

## Clearance cache bounds

The shared clearance cache retains at most 1024 completed hosts, matching the host-policy tracking ceiling, and at most 16 MiB of hostname, Cookie and User-Agent string bytes. Metadata is additional. Entries expire after 30 minutes without cache access; lookup and solve completion prune expired entries under the cache mutex. Capacity evicts the least recently used completed entry. A pass exceeding the byte budget can serve current waiters but is not retained. These are process safety bounds, not claims about clearance validity or an expected production working set

At most 16 different cold hosts may solve concurrently, including work whose callers have all left. There is no background queue: a new host receives `solver concurrency limit reached` (API HTTP 503). Waiters for an already solving host still coalesce at capacity. Each caller cancels only its own wait; shared work retains its independent five-minute deadline. Completion, failure or expiry releases its slot. A host may need another solve after expiry, eviction or rejection by the upstream

The conservative cold-work limit bounds detached solver load independently of unlimited global API admission and per-host concurrency. The cardinality ceiling prevents retained state from exceeding the existing host-policy scale; the byte ceiling also covers unusually large valid solver replies. Thirty minutes trades idle retention for re-solving without asserting a source cookie lifetime. A local synthetic measurement on 2026-12-15 with 2048 cold hosts followed by 1024 retained-host hits and 1024-byte cookies plus 128-byte User-Agents retained 1024 entries and 1192960 logical string bytes, and made no new solves for those retained hits. This measures local cache mechanics, not browser solver throughput or production memory; operators should measure representative workloads before changing these fixed safety limits

Default `/fetch` ordinary 403 recovery uses `serve.forbidden_retries` (default 2); see [routes and exclusions](proxies.md#default-forbidden-recovery). Explicit retry policies retain their existing terminal 403 behavior and fixed route.

The optional operation field `forbidden_retries` in `POST /fetch` overrides `serve.forbidden_retries` for that operation only: integer 0..9 additional ordinary 403 retries, so 4 permits at most five attempts. Omission or null preserves the server setting; 0 disables recovery. All route restrictions, safety exclusions and original deadlines still apply.

With active `discover` on `/fetch`, cold route diagnostics receive the configured
`diagnose.budget` independently of the normal fetch timeout. `delay_before_ms`
runs once before diagnostics and is deducted from the normal budget; the final
GET uses only the remaining time. Delay expiry prevents diagnostics. An explicit
`overall_timeout_ms` and the client's cancellation/deadline still bound both
phases. Shared fills cancel when their last waiter leaves; active fills and
cached state are bounded. See [cached route discovery](proxies.md#discover-and-cache-fetch-routes)
