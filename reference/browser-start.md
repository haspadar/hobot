# First browser request

[Reference](README.md) · [Recipes](../examples/)

For a reproducible browser example, use the included local page, which contains
an `h1`. With a native Hobot (`go run ./cmd/hobot serve`), start its fixture in another
terminal:

```sh
python3 -m http.server 8081 --bind 127.0.0.1 --directory examples/browser-navigation-retry/site
```

Then wait for its heading and return the visible text:

```sh
curl -sS http://127.0.0.1:3030/fetch \
  -H 'Content-Type: application/json' \
  -d '{
    "mode": "browser",
    "request": {"url": "http://127.0.0.1:8081/"},
    "steps": [{"action": "wait_for", "selector": "h1"}],
    "result": {"type": "text", "selector": "h1"}
  }'
```

The browser result has `"status":200` and `"body":"Browser fixture"` (along with response headers). Browser mode starts Chrome on its first request, reuses it, and isolates each scenario's browser context. The fixture URL above is for native Hobot: a container's loopback points to the container itself. The [container check](../scripts/check-container.sh) runs both transports against its own local fixture.
