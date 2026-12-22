# Chromium workflows

[Reference](README.md) · [Recipes](../examples/)

## Per-operation browser mode

Set `"browser_mode":"headless"` or `"browser_mode":"headed"` with `"mode":"browser"` to select Chromium for that operation only. Omission preserves the service setting (`serve.headed` or `serve --headed`). Explicit null, an empty string, any other value or use outside browser mode returns API HTTP 400

```json
{"mode":"browser","browser_mode":"headed","request":{"url":"https://example.com/"},"result":{"type":"html"}}
```

Headless operations need no display. Headed Linux operations use a private Xvfb display; failure to start it fails the operation without falling back to headless. Concurrent operations retain their own selection without changing the service default

## Initial browser readiness

Set `"wait_until":"domcontentloaded"` to proceed when the initial main document
fires DOMContentLoaded. This allows HTML extraction after parser-time JavaScript
and DOMContentLoaded handlers even if an image or another subresource never
finishes. Omission or `"load"` retains the existing load wait. Values are case
sensitive; null, empty strings, unknown values and use in plain mode return API
HTTP 400. This is a per-operation option, not a server default

```json
{"mode":"browser","wait_until":"domcontentloaded","timeout_ms":40000,"request":{"url":"http://127.0.0.1:8081/card"},"result":{"type":"html"}}
```

Readiness applies only to initial navigation, including its HTTP redirects, and
is tied to the main document loader. It does not wait for all asynchronous data
or change how steps and extraction wait; add an explicit `wait_for` when needed.
HTML/text retain current document status and headers; a later scenario navigation
still supplies its own document metadata. A captured response retains its own
metadata. Source 401/403 or Cf-Mitigated stop before steps; ordinary 403 may first use [default alternate endpoint recovery](proxies.md#default-forbidden-recovery)

The existing `timeout_ms` or policy `overall_timeout_ms` still bounds the whole
operation. With `retry_policy`, `attempt_timeout_ms` bounds initial navigation
through the selected event. This option does not make post-response/commit
failures retryable, and steps/extraction never replay. Existing redirect, retry,
cancellation and refusal rules apply. Automatic discovery uses the default load readiness and does not insert steps

Run the [loopback hanging-image example](../examples/browser-readiness/) to compare
both readiness values and verify one initial GET per operation

## Explicit browser delay

Use `{"action":"wait","duration_ms":4000}` in browser `steps` to allow optional asynchronous content time to render before subsequent steps or extraction. `duration_ms` is a required integer from 1 through 30000; `wait` does not accept a selector or `wait_for_response`. Other actions do not accept `duration_ms`. Each delay counts toward the sixteen-step limit

A delay runs once on the current page after initial navigation, within the same `timeout_ms` or policy `overall_timeout_ms`, and caller cancellation interrupts it. It does not extend the budget or restart navigation. With a retry policy, `attempt_timeout_ms` still caps only initial navigation; wait and extraction failures never replay the scenario. Existing initial 401/403/Cf-Mitigated and diagnostic challenge handling runs before steps

Omitting this step preserves current behavior. `wait_for` still waits for a visible element; use it for required content. A fixed delay allows empty optional sections and does not guarantee application readiness. Automatic discovery does not insert it. See the [executable loopback example](../examples/browser-wait/)

## Binary browser responses

Set `mode: "browser"` and `body_encoding: "base64"` with one bodyless GET in `request`, omitting `steps`, `result`, `results`, `wait_until` and `retry_policy`. The result carries original successful response bytes after Chromium content decompression, before charset conversion or DOM serialization. The server-owned output limit defaults to 100 MiB (104857600 bytes), configured by `serve.browser_base64_limit` in `--config` or explicit `serve --browser-base64-limit BYTES`. It must be a positive integer below MaxInt64. Chromium/CDP buffer the body before this check, so it is not a memory or network-read ceiling. Network buffers are configured from the limit, but Fetch interception can buffer more independently. Plain base64 and the ordinary 4 MiB DOM limit remain independent

Ordinary redirects follow browser behavior. Non-2xx final responses or any Cf-Mitigated response return upstream status/headers with empty body and no body_encoding. Challenge redirects are not followed. Only the first main-frame request chain is allowed. Iframe, image, meta-refresh and other new page requests are blocked before sending; source scripts are disabled. A network success is required: truncated success, unavailable CDP bodies and downloads that abort navigation produce service errors without partial bytes, fallback or another GET. Existing browser headers, proxy and host limits remain effective. Both API HTTP and upstream status must be checked before decoding

See the [executable loopback recipe](../examples/browser-bytes/) for PNG, invalid UTF-8, refusals, size limits and interrupted responses. Ordinary browser and plain operation behavior is unchanged
