# Original response bytes through Chromium

Use `body_encoding: "base64"` with one browser GET to capture the successful HTTP response body before DOM and character decoding. This is a generic transport option for authorized sources. It does not execute source scripts, solve challenges, retry a refusal or reveal a response that Chromium makes unavailable

```json
{
  "mode": "browser",
  "body_encoding": "base64",
  "request": {"url": "https://source.example.invalid/pixel.png"}
}
```

A successful result has upstream `status` and `headers`, standard padded base64 in `body`, and `body_encoding: "base64"`. Decode only after checking both the API HTTP status and the upstream status. The bytes are the body after Chromium's HTTP content decompression, without DOM serialization or charset conversion. Upstream headers remain unchanged, so compressed Content-Length describes the wire body rather than the decoded bytes

The server-owned output limit defaults to 104857600 bytes (100 MiB), checked before encoding. Set `serve.browser_base64_limit` in a partial `--config`, or override it with `serve --browser-base64-limit BYTES`. Positive integers below MaxInt64 are accepted. Base64 at the default can occupy 139810136 characters. Network resource/total buffers are configured to the limit/twice the limit, but Fetch interception can buffer independently: Chromium/CDP buffer the body before the output check. This is not a bound on Chromium memory or upstream bytes consumed. Limit caller concurrency to fit memory. Browser slots cover capture, not subsequent HTTP JSON serialization, so browser_concurrency is not a global memory budget. The plain server's `plain_base64_limit` and the ordinary 4 MiB DOM limit do not change

Only the `request` form with a bodyless GET is accepted. Omit `steps`, `result`, `results`, `wait_until` and `retry_policy`; those combinations return API HTTP 400. Existing proxy selection, browser header allowlist, host admission and the operation timeout remain effective. As with ordinary browser navigation, Chromium can replace a supplied Accept header

Only the first main-frame chain is captured. HTTP redirect requests must identify the preceding intercepted request; all other page requests (including iframe, img and meta refresh) are denied before transmission. Normal HTTP redirects retain browser behavior. A response carrying Cf-Mitigated stops before following its redirect. Non-2xx final responses and Cf-Mitigated return API HTTP 200 with upstream status/headers, empty body and no encoding marker. Empty 204/205 successful responses return empty base64. Neither refusal bodies nor challenge scripts are processed

A complete network success is required before returning captured bytes. Interrupted responses, inaccessible CDP bodies and downloads that abort navigation (including attachment responses) return a service error without partial base64. Timeout/cancellation also discard captured bytes. No fallback transport, MIME override, access-control override or second GET is used

## Run the loopback fixture

Use a native local Hobot process so Chromium can reach the fixture's loopback server:

```sh
go run ./cmd/hobot serve --addr 127.0.0.1:3030
```

In another terminal, from the repository root:

```sh
go run ./examples/browser-bytes --api http://127.0.0.1:3030/fetch
```

The fixture checks PNG and invalid UTF-8 byte equality, terminal 403/challenge responses, a success above the old 4 MiB limit, a configured over-limit response, truncated success rejection and one source GET per operation. Browser favicon traffic is ignored by the fixture. It needs no external source or credentials. Ordinary browser DOM extraction and plain encoding keep their existing behavior

The fixture defaults to a 6 MiB successful PNG response (a tiny generated image with padding) and expects the default 100 MiB server limit. To check a smaller CLI override, restart the native server with `--browser-base64-limit 16384`, then run:

```sh
go run ./examples/browser-bytes --size 4096 --limit 16384 --oversized-body 6291456
```

The chunked oversized source sends 6 MiB even with a 16 KiB output limit. This deliberately demonstrates that Chromium Fetch buffering is not bounded by the Network domain buffer settings. For the default success boundary, run the fixture with `--size 104857600`; budget substantially more memory than the source size for Chromium, CDP/base64, Go serialization and client copies

Browser base64 is not accepted in diagnostic plans; their existing Fetch safety guard and text challenge checks remain unchanged

The CDP event queue is bounded and nonblocking. Queue overflow returns a service error without partial bytes. Body capture does not stop request denials, and the owned target is closed before interception detaches so pending requests cannot resume
