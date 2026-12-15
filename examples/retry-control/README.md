# Return the first outcome

Run against a local Hobot instance:

```sh
curl --fail-with-body --silent --show-error http://localhost:3030/fetch \
  -H 'Content-Type: application/json' --data-binary @examples/retry-control/request.json
```

Replace the target URL with your endpoint. The optional top-level boolean `retry: false` skips only Hobot's extra plain retryFetcher attempt, when the caller requires exactly one operation attempt. Omission or `true` preserves the existing single bodyless GET/HEAD policy and its exclusions. Null and non-booleans return API HTTP 400. Browser rejects any explicit retry option; plain chains accept it without gaining replay eligibility. A single entry in `requests` follows the single-request policy.

An upstream 503 returns API HTTP 200 with `status: 503`, upstream headers and the selected response format. Text and base64 are unchanged; named selections retain the existing single-result fallback on an upstream refusal. Service failures still use their own HTTP error code and `error`; check both statuses. No automatic retry follows a completed HTTP 403, HTTP 429 or any presence of Retry-After or Cf-Mitigated (including empty/repeated values). Legacy safe reads retain the existing exception for an idle timeout during the body after 403 headers: one retry can occur without terminal headers. Unexpected EOF or connection reset during that refusal does not qualify. An explicit retry_policy treats an unselected 403 as terminal even on idle timeout. Set retry: false to disable the legacy exception too. Admission, breakers, pacing, providers, Chromium, solver behavior and the assigned proxy are unchanged; this option never switches proxies.

Exercise delayed local HTTP 503 fixtures (one attempt with false, two with omission/true) and validation:

```sh
go test -count=1 -run 'TestPlainRetryOptionDelayed503|TestRetryOption' ./internal/hobot
```

To let Hobot own multiple attempts, use the [bounded policy example](../retry-policy/)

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

The first phase waits for complete response headers from transport entry, including connect and request transmission. Partial headers do not reset it. Body timing observes nonempty transport reads, before automatic gzip decompression with both standard and TLS fingerprint transports. Redirects and each chain request restart the idle interval while keeping the overall deadline and proxy. See [phase precision and retry rules](../../reference/reliability.md#independent-overall-and-idle-limits).
