# Discover HTTP routes through the service

[Recipes](../) · [Endpoint contract](../../reference/http.md#http-route-discovery)

Send [the request template](discover-request.json) to `POST /discover` on a trusted running service. Both content filters are optional strings, combined with AND. The response is only `{"proxies":["east","west"],"direct":true}`. A completed nonmatch is `{"proxies":[],"direct":false}`. Check the HTTP status before decoding success

The endpoint uses the service profile, including `diagnose.proxy_limit`, `diagnose.direct_last`, budget and request defaults. Omit overrides unless needed. `proxy_limit:0` selects every responsive distinct proxy, while 1..256 bounds selection. Without an effective limit only direct is tried. Direct after proxies requires the service's `direct_last:true`

The Go recipe starts a loopback source fixture and sends one HTTP API request. It does not launch a CLI or a solver. Run the recipe alongside the service inside Docker so both share loopback; configure the service for direct discovery for this exercise. Build for the container architecture (use `amd64` instead of `arm64` when needed):

```sh
GOOS=linux GOARCH=arm64 go build -o /tmp/discover-http-example ./examples/discover-http
docker compose cp /tmp/discover-http-example hobot:/tmp/discover-http-example
docker compose exec hobot /tmp/discover-http-example
```

Expected output with the direct-only service defaults:

```json
{"proxies":[],"direct":true}
```

Chromium capture stays in Docker and aborts navigation before sending the source request. Only the subsequent plain diagnostic reaches the fixture. The endpoint does not produce report files. A broken route is skipped if another route completes; capture failures, shared admission errors, complete infrastructure failures and interruption use non-success HTTP statuses, even after an earlier match for budget/cancellation
