# Architecture and sizing

Hobot handles one synchronous operation per request. The caller owns scheduling, site-specific interpretation and storage. [FetchHandler](../internal/hobot/) validates the operation, sets the deadline and dispatches to a transport. See the [code map](../CONTRIBUTING.md#architecture).

- Plain HTTP uses an operation-scoped cookie jar across ordered requests
- Chromium reuses a browser process and isolates each operation in a separate context. Steps and captures belong to one page target
- Supplied HTML, plain responses and browser snapshots share the same bounded [HTML evaluator](extraction.md)
- The HTTP service holds shared admission and failure state across callers. A separate CLI process cannot coordinate independent clients

## Concurrency

Start with the configured host limit and a single browser operation. Count tasks waiting for admission, active operations and browser descendants when estimating capacity. A per-host limit does not bound total memory across many hosts. For the precise admission and retry rules, see [reliability](reliability.md).

## Response memory

Base64 output requires room for both raw and encoded data, plus intermediate copies and the JSON envelope. The browser may buffer more data than the configured output limit. Size workloads against the whole process tree. See the [local capacity measurement](browser-capacity.md).
