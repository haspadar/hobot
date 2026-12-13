# Delay before ordinary HTTP

Use top-level `delay_before_ms` for a cancellable pause before a plain operation, including the first call. For serial media fetches, submit a separate operation for each file and wait for its response before submitting the next. `800` and `4000` mean 800 ms and 4 seconds respectively

```sh
curl --fail-with-body http://127.0.0.1:3030/fetch \
  -H 'Content-Type: application/json' --data-binary @examples/plain-delay/request.json

go run ./cmd/hobot fetch --delay-before-ms=4000 --timeout-ms=10000 \
  https://media.example.invalid/photo.jpg
```

Replace the documentation target with an authorized URL. The HTTP example disables the optional ordinary retry. The direct CLI GET retains its existing raw body output and does not provide API route selection, host policy, base64 or Hobot retries. Its timeout covers the pause, headers and body; interruption cancels the pause

Run this executable demonstration without an external service or target:

```sh
go run ./examples/plain-delay
```

It starts a loopback target and an in-process HTTP adapter, then checks the Go fetcher, HTTP API and CLI dispatcher, using 40 ms to keep the example quick. For native production server limits, use `hobot serve`; the minimal in-process adapter intentionally has no shared host policy

## Go embedding inside this module

The Go service code is in `internal/hobot`, so Go permits this import only from within the Hobot module tree. The supported cross-project interface is HTTP. The executable example supplies the same code as this fragment:

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
result, err := (&hobot.PlainFetcher{}).Fetch(ctx, hobot.Operation{
    Mode: "plain",
    DelayBeforeMS: 4000,
    Requests: []hobot.Request{{Method: http.MethodGet, URL: targetURL}},
})
```

Direct embedding supplies normalized `Requests`, methods and a context deadline. `PlainFetcher` does not install an operation timeout or shared server limits; `FetchHandler`/`serve` own API validation, total budget and policy composition

## Scope and limits

| Case | Meaning |
| --- | --- |
| Range | Integer 0..30000 inclusive; absent or zero adds no pause |
| Invalid input | Null, fractions, strings, booleans, negative values and values above 30000 return API 400 |
| Browser | Positive values return API 400; zero remains a no-op; use browser steps for page settling |
| First operation | Waits the full requested pause before the first source request |
| `requests` chain | One pause before the first entry; no pause between entries; no batch API is added |
| Attempts | One pause outside legacy/explicit retry loops and attempt timers; no extra pause per redirect or solver exchange |
| Total budget | Pause consumes `timeout_ms`, or `overall_timeout_ms` when an existing retry policy permits that field; it never extends either limit |
| Idle timeout | Source transport silence only, so the caller pause is outside idle timing |
| Concurrent operations | Independent pauses may expire together; this is not a shared 4-second rate limiter |
| Neighbours | No host lease, pacing reservation or circuit update while waiting; existing global operation capacity still applies |
| Server policy | Existing host admission, pacing, circuits, routes and retry eligibility still apply after the pause |

A deadline shorter than the pause is valid but yields a service 504 before any source request; caller cancellation interrupts it too. Budget additional room for host admission and transfer: a 4000 ms pause under a 4000 ms total cannot complete a fetch. Default retries remain enabled unless separately disabled. A new operation pays its pause again; retry backoff remains separately controlled by `retry_policy`. This option adds no route changes or refusal handling
