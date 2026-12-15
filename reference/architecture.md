# Architecture and sizing

Hobot handles one synchronous operation per request. The caller owns scheduling, site-specific interpretation and storage. [FetchHandler](../internal/hobot/) validates the operation, sets the deadline and dispatches to a transport. See the [code map](../CONTRIBUTING.md#architecture).

- Operation preparation is a pure transformation: the accepted JSON request form stays serializable, while execution uses one ordered request list. Validation can be repeated without modifying the input, including explicit idle zero and empty retry error selections
- Plain HTTP uses an operation-scoped cookie jar across ordered requests
- Chromium reuses a browser process and isolates each operation in a separate context. Each operation owns its tab, listener callbacks, asynchronous CDP calls and diagnostic cleanup, and stops them before returning. Steps and captures belong to one page target; cancelling an operation leaves the shared process available
- Supplied HTML, plain responses and browser snapshots share the same bounded [HTML evaluator](extraction.md)
- The HTTP service holds shared admission and failure state across callers. A separate CLI process cannot coordinate independent clients

## Concurrency

Start with the configured host limit and a single browser operation. Count tasks waiting for admission, active operations and browser descendants when estimating capacity. A per-host limit does not bound total memory across many hosts. For the precise admission and retry rules, see [reliability](reliability.md).

## Response memory

Base64 output requires room for both raw and encoded data, plus intermediate copies and the JSON envelope. The browser may buffer more data than the configured output limit. Size workloads against the whole process tree. See the [local capacity measurement](browser-capacity.md).

## Diagnostic presentation

Diagnostic execution publishes typed progress events through a single observer method. It does not inspect terminal modes or presentation flags. A named output policy selects JSON, concise text, verbose progress or the interactive tree. One outcome description supplies stable codes, short labels, details and semantic categories; renderers choose colors and layout. Stop descriptions count observed failures independently of successful results. The terminal adapter preserves verbose output; the tree adapter translates events to safe text, counts and timings. Operations, request URLs, response bodies, cookies and replay storage never cross into `internal/discoveryui`

The presentation uses tview TreeView and tcell for input, hit testing, focus, scrolling, resize and terminal restoration. Stable branch nodes retain expansion and selection; unchanged details are reused. The session owns serialized updates, idle timer shutdown and application Stop, including terminal failures. New attempts follow until manual input. Wheel input uses the standard TreeView Move navigation, matching arrows so that later redraws preserve the manually selected row and viewport. Replay preparation belongs to the CLI and runs once before the completed interactive report; the same prepared commands are used after terminal restoration
