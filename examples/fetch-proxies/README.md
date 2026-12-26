# Select proxy endpoints for fetch

[Recipes](../) · [Routing contract](../../reference/proxies.md#select-an-endpoint-set)

Use [the endpoint list](request.json) to restrict a fetch to configured aliases
returned by `POST /discover`. Change the aliases and URL for your service.
Ordinary eligible 403 retries remain inside that list and share endpoint
occupancy; exhaustion returns the last response and there is no direct fallback

Use [cached HTTP discovery](cached-request.json) for one bodyless plain GET.
`discover:true` uses the one-hour TTL without content conditions. The object
accepts a positive `ttl`, nonempty `contains` and a Go regexp `matches`, combined
with AND. Diagnostics use every responsive configured endpoint, never direct,
and do not forward caller headers or credentials. Subsequent fetch preserves
the original operation contract. Captured User-Agent, Accept and Accept-Language
become defaults on cold and warm hits; explicit caller headers override them
case-insensitively. Caller maps and credentials never enter cached defaults

Do not combine active discovery or the list
with `proxy`, including an empty string

Entries are shared across paths on the same origin with the same conditions
and TTL. Cold diagnostics have `diagnose.budget` followed by the normal fetch
budget, bounded by caller cancellation and explicit overall deadlines.
`delay_before_ms` precedes diagnostics once and is deducted from that normal
budget; the selected GET receives only the remainder. A 403
removes its route from that cache generation even when no retry remains;
refresh occurs on a later request, within the existing safety limits

The local regressions use only loopback proxy fixtures and fake time. Run the
non-browser cases from the repository root:

```sh
go test -race -shuffle=on ./internal/hobot -run 'TestFetch(Selection(Validation|Rotation|Forbidden|Shared|Discovery|Wire|Cold)|DiscoveryCache)' -count=1
```

Browser byte recovery is covered by `TestFetchSelectionBrowserBytesLocal`.
Compile that test for the container architecture and run it inside the service
container with `HOBOT_REQUIRE_CHROME=1`. Keep all browser work in Docker and
check the HTTP API status before reading the upstream `status`
