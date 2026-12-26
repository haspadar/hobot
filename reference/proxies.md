# Routes and transport settings

[Reference](README.md) · [Recipes](../examples/)

## Proxy routes and concurrency

See the [example proxy config](../examples/proxy-routing/proxies.json). Update the
endpoint addresses for your environment and start the server:

```sh
hobot serve --proxy-config examples/proxy-routing/proxies.json
```

Set `"proxy": "east"` in a `plain` or `browser` operation to use a named endpoint or
`"proxy": "outbound"` to cycle through a pool. Each concurrent `POST /fetch`
is an independent operation. For example, two callers selecting `outbound`
can fetch through different endpoints at the same time. An operation keeps
its endpoint for request chains, redirects and explicit retry policies. Default ordinary 403 recovery may select another unused endpoint in the same pool.
Chromium applies the endpoint to the isolated browser context, including
subresources.

When `POST /fetch` omits `proxy`, the service rotates across all configured
`proxies`, in sorted alias order. No named pool is required. Only configure
endpoints trusted for this traffic. Identical endpoint URLs share one slot.
Each service instance tracks its own active operations across all callers.
Automatic selection skips endpoints in use, including those selected explicitly
or through a pool. Named routes and pools still allow concurrent use.

For Chromium the selector also skips endpoints with URL credentials.
If no compatible endpoint is free, the service returns HTTP 503 without
sending a request. Availability means idle in this service. There is no
connectivity probe. Ordinary 403 recovery is described below.
The endpoint is released when the operation ends, including failure or cancellation.

To retain the previous transport behavior, send `"proxy": ""`. This is also
the default with no endpoints configured. Ordinary HTTP then honors environment
proxy settings. Direct operations exported by discovery include the empty string.
Unknown names return HTTP 400. Chromium rejects explicit endpoints with URL
credentials and named pools containing them.

Endpoint schemes are `http`, `https`, `socks5` and `socks5h`. Credentials may
be included as URL user information. Keep the configuration file private.
For Docker, mount the file read-only and use proxy addresses reachable from
inside the container.

The optional global limit `max_concurrency` is shared across routes and modes,
in addition to the per-host limit. `--max-concurrency N` overrides the file.
Zero or omission leaves the global limit unset. Set `browser_concurrency` or
`--browser-concurrency N` to run multiple isolated Chromium contexts in one
process. The flag overrides the file, and the default is one. A full limit
returns HTTP 503.

## Select an endpoint set

Send `"proxies": ["east", "west"]` to rotate only through configured endpoint
aliases, such as those returned by `POST /discover`. The array must be nonempty
and contain unique nonempty endpoint names. Pools, unknown aliases, duplicate
names and aliases pointing to the same endpoint URL are rejected before I/O.
Browser lists must contain only compatible endpoints without URL credentials

Initial selection and eligible ordinary 403 retries stay inside this list.
Occupancy is shared with explicit routes, pools and other automatic callers.
A busy list returns HTTP 503; it never falls back to another configured endpoint
or direct. Chains, writes, explicit retry policies and browser operations keep
their normal fetch contract and retry restrictions

`proxy`, including `"proxy":""`, `proxies` and active `discover` are mutually
exclusive. `discover:false` is inactive and may accompany another selector.
Explicit null, incorrect types and invalid options are rejected before I/O.
Requests without the new fields retain existing behavior

## Discover and cache fetch routes

For one bodyless plain GET, use `"discover":true` or an object:

```json
{
  "discover":{"ttl":"6h","contains":"example","matches":"example"},
  "request":{"url":"https://example.invalid/catalog"}
}
```

The object accepts only `ttl`, `contains` and `matches`. TTL is a positive Go
duration and defaults to `1h`. The optional nonempty substring and Go regular
expression combine with AND. URL credentials and sensitive query parameters,
malformed query strings, other methods, request chains and browser mode are rejected before diagnostics. The query checks include `auth` and `key` regardless of case. Use only public URLs safe to send to every configured proxy. Parameter names cannot identify every secret

Autoselection calls the same internal implementation as `POST /discover`,
forcing `proxy_limit=0` and `direct_last=false` independently of the profile.
It captures Chromium headers inside Docker without contacting the source and
makes only ordinary HTTP diagnostic GETs. It never forwards caller headers,
cookies or credentials to diagnostic candidates, calls solvers or tests unsafe
operations. Each generation retains only captured `User-Agent`, `Accept` and
`Accept-Language` as defaults for the selected GET, on both cold and warm cache
hits. Explicit caller headers override them case-insensitively. Merging copies
the caller map; no caller headers enter the cache. The subsequent fetch keeps
explicit headers, results, transport options and its supported solver/retry
contract on the selected route

The cache belongs to one service process. Scheme, normalized hostname,
effective port, conditions and TTL identify an entry; paths and queries share
it. Matching one path does not prove that other paths have identical content.
There is no persistent cache or background refresh. Expiry or an exhausted
entry starts diagnostics on a later request. No matching endpoint returns an
explicit HTTP 503 error without direct fallback. Busy diagnostics skip occupied
endpoints; successful free endpoints can populate the entry. If no endpoint
matches and some are busy, HTTP 503 reports capacity without caching exhaustion

Concurrent cold requests share one fill. A cancelled caller stops only its own
wait; the last departing waiter cancels the fill and new callers start fresh.
The configured `diagnose.budget` bounds cold work separately from the normal
`timeout_ms` fetch budget. `delay_before_ms` runs once before diagnostics or any
source contact and consumes the normal budget; the GET receives only its
remaining time. Diagnostics do not consume that remainder. A delay exceeding
the normal budget fails before diagnostics. Caller cancellation, client deadlines and explicit
`overall_timeout_ms` bound both phases. The response write deadline includes
diagnostics and fetch. Diagnostics and the final fetch share proxy occupancy,
host admission and one outer operation slot

The cache retains at most 1024 entries and 16 MiB of logical alias and captured-header storage
(slice references, header key/value references and string bytes, with fixed-size
digest keys and additional metadata). Expired entries are pruned on lookup; capacity evicts the least
recently accessed entries. Oversized results serve current waiters without
retention. At most 16 fills run concurrently, including cancelled work that has
not yet returned; there is no background queue

Every attributable 403 excludes its endpoint from that cache generation,
including the last response when recovery is disabled or exhausted. A late old
response cannot invalidate a newer entry. Existing ordinary 403 safety guards,
retry budgets and deadlines still apply. Busy cached endpoints do not remove
entries or cause rediscovery; they return capacity or preserve the last 403.
Refresh never adds extra attempts to the current operation

See [the request templates and local regressions](../examples/fetch-proxies/)

## Browser TLS fingerprint

A plain operation can make its TLS handshake and HTTP/2 frames look like a real
browser by setting `tls_fingerprint` to a profile from the tls-client catalog
(for example `chrome_154`, `firefox_148`, `safari_27_2`):

```json
{"request":{"url":"https://example.com"},"tls_fingerprint":"chrome_154"}
```

Omission or an empty string keeps Go's default transport. The profile changes
only the wire layer — the TLS ClientHello (JA3/JA4) and the HTTP/2 SETTINGS,
WINDOW_UPDATE and pseudo-header order — while cookie handling, redirects,
retries, size limits and JSON extraction stay unchanged. It can be combined
with `solver: "flaresolverr"` to earn a FlareSolverr pass and fetch behind Cloudflare
with the browser fingerprint; it cannot be combined with
`retry_policy.read_only_post`, and is rejected in browser mode. Unknown names
return HTTP 400.

The fingerprint does not inject a browser User-Agent or other headers: the
caller supplies the headers that match the profile, as with the default plain
transport. A browser TLS fingerprint sent together with Go's default User-Agent
is a contradiction some protections detect, so always pair the profile with a
matching User-Agent. With `solver: "flaresolverr"` the User-Agent comes from the
FlareSolverr pass instead of the caller, so the profile should match the
solver's browser (Chrome). Discovery tries a fingerprinted plain request before
Cloudflare solvers and browser, recording every method's outcome.

## Cloudflare bypass

A plain request can solve Cloudflare before fetching: set `"solver": "flaresolverr"` on the request. Hobot earns the pass through an external FlareSolverr-compatible service, caches it (the `cf_clearance` cookie and User-Agent) per host, and applies it as `Cookie` and `User-Agent` headers. Each protected outgoing request drops its host pass on a network failure or a 403/`Cf-Mitigated` response, including intermediate requests in a chain. Caller cancellation and result processing errors (such as invalid JSON or a body limit) preserve the pass. Browser mode rejects the flag.

The solver is off unless the service is started with its address:

```sh
go run ./cmd/hobot serve --flare-solverr http://127.0.0.1:8191
```

Three flags tune the solving:

| Flag | Default | Meaning |
| --- | --- | --- |
| `--flare-solverr-timeout` | `60s` | Local deadline per solve attempt (at least `1ms`) |
| `--flare-solverr-attempts` | `3` | Solve attempts in a row before giving up |
| `--flare-solverr-backoff` | `500ms` | Pause between attempts |

A solve can take its full per-attempt timeout and retries need room, so a Cloudflare request should set a generous `timeout_ms` (up to 300000). Concurrent callers for one host share a solve bounded to five minutes; each caller waits with its own deadline, and its cancellation does not cancel the shared work. Only temporary solver failures (network errors, attempt timeouts, HTTP 429/5xx and challenge failures) are retried. Malformed replies, incomplete passes and other HTTP errors fail immediately.

Solver aliases come from `diagnose.solvers`, shared by discovery and serve. Native defaults provide `flaresolverr` and `byparr`; Compose uses the same aliases with private sidecar endpoints. Custom names are preserved. An empty list disables named solvers. Explicit `serve.flare_solverr` overrides the built-in FlareSolverr endpoint (empty disables that built-in alias), but never overrides an explicitly configured named endpoint. Deprecated `cloudflare: true` still uses only `serve.flare_solverr`. Do not combine the two fields, including `cloudflare: false`. Without either field no solver runs. Browser requests reject solver selection. Each request in a chain selects independently. Cache entries, concurrent solve coalescing and eviction are isolated by host, solver alias and proxy route.

A plain operation can combine a configured proxy route with `solver` (or deprecated `cloudflare: true`). The solver earns the clearance through the same proxy as the pass-applied source request, so the IP-bound clearance is usable. Hobot forwards the route to FlareSolverr in the request body and to Byparr in the `X-Proxy-Server`/`X-Proxy-Username`/`X-Proxy-Password` headers. An omitted endpoint port is filled with the scheme default before forwarding. Credentials that cannot be sent unchanged in an HTTP header, such as values with leading or trailing spaces, control characters or malformed UTF-8, are rejected before the solver request. Solver redirects are not followed so proxy credentials are never forwarded to another endpoint.

Discovery tests all configured solvers over HTTP first (`method: "cloudflare"`), then over TLS (`method: "cloudflare_tls"` with `tls_fingerprint: "chrome_154"`), preserving configured order within each group and across eligible proxy routes. Both export plain operations naming the selected solver; TLS exports also include the fingerprint. Solvers run through configured proxy routes or direct, never inside Chromium.

An explicit discovery `--flare-solverr` uses the matching configured alias, or `flag` when no alias matches. Before replaying `flag`, register that alias with the same endpoint in the receiving service configuration. The request never supplies an endpoint URL and never falls back to another solver.

Solver-protected source requests and their redirects connect directly, ignoring
`HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY`, in both serve and discovery, unless a
proxy is selected explicitly or automatically. Ordinary plain requests without a
selected endpoint retain their usual environment proxy behavior. Managed solver containers also connect directly;
Hobot does not forward environment proxies to their browsers. External solvers
must use the same public egress IP as Hobot's source connection for the pass to
apply: a remote solver with a different exit IP cannot supply an IP-bound
clearance usable by this service. When a proxy route is selected, that
route replaces the direct egress for both the solver and the pass-applied source
request, so the exit IPs match by construction.

## Default forbidden recovery

`serve.forbidden_retries` accepts 0..9 additional retries, default 2; 0 disables recovery. For a single bodyless plain GET/HEAD or initial browser GET, an ordinary 403 may retry after 250ms through a free compatible endpoint whose URL has not been used by this operation. Automatic routing uses configured endpoints; a named pool stays within that pool. Explicit endpoint names and explicit empty routes remain pinned. There is no direct fallback. Exhaustion returns the last 403; without an alternative there is no extra wait.

`retry:false`, any explicit `retry_policy`, POST, request chains, solver selection, legacy Cloudflare, recognized challenges (including decoded plain/base64 refusals up to 4 MiB; larger or malformed encoded refusals prevent replay), any Cf-Mitigated or Retry-After header prevent recovery. Browser recovery starts a fresh context before steps and extraction; steps never replay. Base64 initial GET is supported when the refused body has a known Content-Length within 4 MiB and the configured byte limit, and bounded streaming can classify it as an ordinary refusal. Unknown, oversized or unreadable refusal bodies prevent retry; returned refusal data remains metadata-only. Alternate attempts obey host pacing, capacity, circuit state, global/browser concurrency and the original deadline. A started attempt's failure remains a service error. Other statuses do not gain retries on alternate routes.

The optional operation field `forbidden_retries` in `POST /fetch` overrides `serve.forbidden_retries` for that operation only: integer 0..9 additional ordinary 403 retries, so 4 permits at most five attempts. Omission or null preserves the server setting; 0 disables recovery. All route restrictions, safety exclusions and original deadlines still apply.
