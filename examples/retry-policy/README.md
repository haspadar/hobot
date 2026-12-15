# Let Hobot execute a bounded retry policy

Start the native server from the repository root in one terminal:

```sh
go run ./cmd/hobot serve --addr 127.0.0.1:3030
```

In another terminal, run:

```sh
go run ./examples/retry-policy
```

The example starts a loopback upstream, sends exactly one `POST /fetch`, and verifies upstream HTTP 500, 500, 200, exactly three upstream calls and minimum gaps of 500ms and 1000ms. It prints a JSON report. Use `-api http://127.0.0.1:PORT/fetch` for another native local server. A container needs a reachable upstream address; the loopback fixture assumes a native server on the same machine.

The operation sets `retry_policy` to `{"attempts":3,"backoff_ms":500,"max_backoff_ms":30000,"statuses":[500]}`, `attempt_timeout_ms:120000`, `idle_timeout_ms:30000` and `overall_timeout_ms:365000`. The attempt count includes the first call. Delay doubles after each failure, capped at 30000ms; there is no jitter. Three full 120-second attempts plus delays need 361500ms before admission and processing overhead, so this example reserves 365000ms overall. A shorter total is accepted as an explicit caller choice and can stop the operation earlier. Hobot never silently raises a budget or guarantees every configured attempt will fit.

Omit `max_backoff_ms` for a 30000ms ceiling; omit `statuses` for [502,503,504]. HTTP 500 requires explicit opt-in. An empty `statuses:[]` retries only temporary transport failures. Cancellation, overall expiry, 403 and challenge markers never trigger a replay. Retry-After remains terminal for statuses other than explicitly opted-in 429. Terminal HTTP responses retain their status, headers and body; exhausted transport/attempt/idle failures return a service error without a partial body. There is no implicit retry after the policy. One proxy route and host lease cover the entire operation.

See the [field table and precedence](../../reference/reliability.md#explicit-plain-retry-policy) and [scenarios](#control-attempts-and-delay).

## Explicit rate-limit waiting

```sh
go run ./examples/retry-policy -rate-limit
```

This mode sends one API call with `statuses:[429]` and two total attempts. The loopback upstream returns 429 with `Retry-After: 1`, then 200. The example verifies the second call arrives at least one second later and prints the actual gap. Omission, `retry:false`, `retry:true` and policies without 429 do not retry 429.

429 waits for max(backoff, Retry-After), supporting delta seconds and HTTP dates. The server pause is never shortened by max_backoff_ms. Beyond 30 seconds or the remaining overall deadline, the original 429 is returned intact. Missing Retry-After waits at least one second; invalid, empty or multiple values fail closed. All attempts retain one route and host lease; additional attempts in this policy use the shared host pacer. Attempt timeouts do not include waiting; cancellation and the overall budget do.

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

The attempts include the first; delays are 500ms and 1000ms, capped by max_backoff_ms (default 30000). Statuses default to [502,503,504]; use [] for transport failures only. The total includes admission, attempts and delays; 361500ms covers three full 120-second attempts plus delays before overhead. The 365000ms total reserves some overhead and the separate 30-second idle timer detects upstream silence. Earlier cancellation or any shorter deadline can prevent later attempts. No extra implicit retry follows exhaustion, no exit changes during retries, and 403/challenge refusals are terminal. Retry-After remains terminal except for explicit 429 opt-in or selected 5xx with retry_after_5xx on safe plain GET/HEAD. See [field constraints and precedence](../../reference/reliability.md#explicit-plain-retry-policy) and the [runnable local upstream fixture](../../examples/retry-policy/).

To opt into rate-limit retries on the same route, set `"retry_policy":{"attempts":2,"backoff_ms":500,"statuses":[429]}`. One API call can then receive 429 and recover to 200. Hobot waits for max(backoff, Retry-After), accepting delta seconds or HTTP dates. It never truncates the server pause to max_backoff_ms. A pause beyond 30 seconds or the remaining overall deadline returns the original 429. Without the header, it waits at least one second; malformed, empty or multiple values return the original 429. Cancellation interrupts the wait. Every extra attempt uses the shared host pacer, one host lease and the selected proxy. This does not enable challenge/403 retries or change other statuses with Retry-After. Run `go run ./examples/retry-policy -rate-limit` to verify the delay and recovery locally.
