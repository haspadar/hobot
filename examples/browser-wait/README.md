# Wait for optional asynchronous sections

Run a native local Hobot with Chromium available, then run this fixture from the repository root:

```sh
go run ./cmd/hobot serve --addr 127.0.0.1:3030
go run ./examples/browser-wait
```

The fixture serves only loopback pages. General content is present immediately; an optional section is appended 800 ms after DOMContentLoaded. A third page has no optional section. It verifies early extraction, extraction after an explicit delay, a valid empty page, original document status/headers and exactly one initial GET per Operation

```json
{
  "mode": "browser",
  "wait_until": "domcontentloaded",
  "request": {"url": "http://127.0.0.1:8081/card"},
  "steps": [{"action": "wait", "duration_ms": 4000}],
  "result": {"type": "html"},
  "timeout_ms": 40000
}
```

`wait` accepts integer `duration_ms` from 1 through 30000 and no selector or response capture. It delays subsequent steps and extraction on the current page; it does not assert that rendering is complete. Choose the delay and total budget from the caller's known page behavior. Prefer `wait_for` when an element is guaranteed to exist; waiting for an optional selector can time out on valid empty pages

The existing sixteen-step limit and one overall deadline include every wait. Cancellation interrupts it, and wait or extraction failures never replay navigation or earlier actions. With `retry_policy`, `attempt_timeout_ms` still bounds only initial navigation; `overall_timeout_ms` bounds the complete Operation. Initial refusal handling runs before steps

An explicit [diagnose plan](../diagnose/) can put the same step in `operation.steps` or `step_sets`; successful export keeps the delay. Automatic discovery never adds a delay
