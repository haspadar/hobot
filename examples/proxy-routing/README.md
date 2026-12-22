# Use proxies and run operations concurrently

The operator defines proxy and pool names in the [server configuration](../../reference/proxies.md#proxy-routes-and-concurrency). Use those names in the top-level `proxy` field. The [example config](proxies.json) defines two local proxy addresses. Set them to reachable proxy endpoints before running `hobot serve --proxy-config examples/proxy-routing/proxies.json`. This example takes the next exit from the `outbound` pool:

[Request body](request.json)

```sh
curl --json @examples/proxy-routing/request.json http://127.0.0.1:3030/fetch
```

To rotate across all free configured endpoints without selecting a pool, omit the `proxy` field. With the example configuration, sequential operations start at `east`, then use `west`, then return to `east`. Busy endpoints are skipped. Send `"proxy": ""` for the native transport.

```sh
curl --json '{"request":{"url":"https://example.org/"}}' http://127.0.0.1:3030/fetch
```

To run two jobs through specific endpoints, send separate concurrent `POST /fetch` requests with `"proxy": "east"` and `"proxy": "west"`. Use the pool name in both requests to let the service select their endpoints in round-robin order across all callers. See the [plain request](plain-request.json) for a named endpoint. The same field works with a chain defined in `requests`. Each operation keeps its assigned exit for its entire lifetime. In plain mode this covers the HTTP chain, redirects and automatic retry. In browser mode it covers navigation, page requests and subresources.

Use concurrent HTTP calls for independent operations. Items in `requests` run sequentially as one plain operation. The server applies its per-host limit and pacing, plus any configured global limit. To overlap browser operations, set `browser_concurrency` in the configuration or pass `--browser-concurrency` at startup. The browser limit defaults to one. A full limit returns service HTTP 503 with an `error` field.

An unknown name returns HTTP 400. A browser route must use endpoints without URL credentials. A plain operation can combine a configured proxy with a `solver` alias (or deprecated `cloudflare: true`): the solver earns the clearance through that same proxy.

## One attempt per parallel batch item

For independent concurrent downloads, send a separate operation per item with `retry:false`:

```json
{"retry":false,"request":{"url":"https://files.example.invalid/file-a"}}
```

```json
{"retry":false,"request":{"url":"https://files.example.invalid/file-b"}}
```

The client may send these API calls concurrently; each is one upstream attempt. Alternatively set `retry_policy:{"attempts":1,"backoff_ms":500}` without `retry`. Do not put batch items in `requests`: that field is a sequential chain. Check the API HTTP code separately from the result's upstream status. See [retry control](../../examples/retry-control/).

An ordinary 403 on one safe GET/HEAD may use another free endpoint automatically (two additional attempts by default). A selected pool stays within its members; a named endpoint stays pinned. Set `serve.forbidden_retries` to 0 in a `--config` override to disable this behavior. Explicit `retry:false` or `retry_policy` suppresses this fallback. See [the full exclusions](../../reference/proxies.md#default-forbidden-recovery).
