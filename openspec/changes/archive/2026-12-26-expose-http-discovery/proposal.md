## Why
HTTP clients need synchronous plain HTTP route discovery using the running service profile, without invoking the CLI or receiving diagnostic reports.

## What Changes
- Add POST /discover with strict URL, HTTP transport, optional proxy limit and string content predicates
- Reuse HTTP diagnostic capture, routes, redirects and verdicts under shared service admission and cancellation
- Return only successful proxy aliases and direct success; preserve infrastructure and interruption errors
- Publish OpenAPI, reference, a local recipe and diagnostic skill guidance

## Impact
The existing fetch, extraction and CLI contracts remain unchanged. Discovery uses the service profile and never prepares solvers or writes reports.
