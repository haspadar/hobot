# Fetch a page behind Cloudflare

For a page behind Cloudflare, add `solver: "flaresolverr"` to a plain request. Hobot earns the pass through its FlareSolverr service and applies it as `Cookie` and `User-Agent` headers:

[Request body](request.json)

```sh
curl --json @examples/cloudflare/request.json http://127.0.0.1:3030/fetch
```

Choose a configured alias from `diagnose.solvers`; native defaults provide FlareSolverr and Byparr, and Compose maps both aliases to private sidecars. Unknown or disabled aliases return HTTP 400. Solving can take up to the per-attempt timeout, so give the request a generous `timeout_ms`. Browser mode does not support solver selection. A configured solver must return a transferable pass containing a nonempty `cf_clearance` and User-Agent. Even if the solver loads the target page, a response without that cookie fails with `incomplete pass`: Hobot requests a pass, not the solver's page body. If ordinary HTTP succeeds with the required request headers, use plain without a solver. See [Cloudflare bypass](../../reference/proxies.md#cloudflare-bypass).
