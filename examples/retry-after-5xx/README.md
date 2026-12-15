# Wait for Retry-After on selected 5xx

Start a native local server from this checkout, then run the fixture in another terminal:

```sh
go run ./cmd/hobot serve --addr 127.0.0.1:3030
go run ./examples/retry-after-5xx
```

The fixture starts two loopback HTTP servers. One API call follows a redirect
from 127.0.0.1 to localhost, receives 503 with Retry-After: 1, replays the original
chain and receives 200. It verifies both original and final request counts,
unchanged paths and queries, the body and a delay of at least one second despite
max_backoff_ms: 100. No donor, external site or Chromium is used. Change the API
address with `-api http://127.0.0.1:PORT/fetch`; run the service natively so it can
reach the fixture's loopback listeners

For agents, add `retry_policy.retry_after_5xx: true` only to one safe, bodyless
plain GET/HEAD. It defaults to false and rejects browser, POST (including
read_only_post), other writes, chains and Cloudflare. Keep all retries inside
one Operation; do not add a caller retry loop or change proxy routes

Select the desired 5xx in `statuses` (default [502,503,504]). `redirect_hosts`
remains optional and must include every permitted hostname when used. It does
not allow an unlisted redirect target. The following policy is the fixture's
generic contract; use the actual authorized URL and hostnames:

```json
{
  "request": {"url": "https://source.example.invalid/start?cursor=pear"},
  "retry_policy": {
    "attempts": 2,
    "backoff_ms": 100,
    "max_backoff_ms": 100,
    "statuses": [503],
    "retry_after_5xx": true,
    "redirect_hosts": ["source.example.invalid", "catalog.example.invalid"]
  },
  "attempt_timeout_ms": 1000,
  "overall_timeout_ms": 5000
}
```

Exactly one valid Retry-After value accepts nonnegative integer seconds or an
HTTP date. Waiting respects both backoff and the server pause, without capping
the server pause to max_backoff_ms. Zero and past dates still respect backoff.
Empty, malformed or repeated values, a pause above 30 seconds or insufficient
remaining overall time return the original upstream status, headers and body.
Cancellation interrupts waiting; attempt timeouts cover attempts, while the
overall deadline covers admission, delays and all attempts. Without Retry-After,
existing selected-status behavior remains. The flag never enables unselected
statuses, incomplete response bodies, 401/403 or Cf-Mitigated challenges

Local regressions:

```sh
go test -race -shuffle=on -run '^TestRetryAfter5xx' ./internal/hobot
```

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
terminal. Run the [executable local redirect → 503 → 200 fixture](../../examples/retry-after-5xx/)
with one API call and no external sources
