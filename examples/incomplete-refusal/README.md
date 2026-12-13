# Interrupted HTTP refusal diagnostic

Run from the repository root with Go and a locally built Hobot. This starts only a loopback origin and loopback Hobot server; both are stopped on exit. No external source, browser, solver or proxy is used

```fish
go build -o /tmp/hobot ./cmd/hobot
go run ./examples/incomplete-refusal --hobot /tmp/hobot
```

The origin advertises Content-Length 100, writes `refused` and closes. The example uses an ordinary plain HTTP Operation with base64 output requested and the default retry policy

For upstream 403, expect API HTTP 200, exactly one origin request, and the following JSON (additional normal origin headers may appear):

```json
{"status":403,"headers":{"Content-Length":["100"]},"body":"","body_error":{"code":"incomplete_body","message":"unexpected EOF"}}
```

The status still classifies the donor refusal. `body_error.code` is stable; its message is a transport diagnostic. Empty `body` contains no truncated bytes; neither `body_encoding` nor named results is returned. A chain stops at the interrupted response. Clients must not treat this body as a complete refusal document

For upstream 200, expect two attempts under the existing default retry, followed by service HTTP 502 with `{"error":"unexpected EOF"}`. No partial data is returned. This distinction prevents a truncated successful download from being accepted

Existing selected 5xx retries remain bounded by the chosen policy. Cancellation, idle/overall timeouts, output limits, complete HTTP replies, redirects, authorization and DNS behavior retain their contracts. This diagnostic adds no refusal recovery or protection bypass
