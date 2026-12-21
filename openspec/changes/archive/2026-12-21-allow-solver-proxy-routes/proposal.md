# Allow explicit proxy routes with solver selection

## Why

FlareSolverr and Byparr both accept a per-request proxy, but Hobot stubs the proxy out of solver requests. The proxy+solver combination is rejected in serve (`operationFetcher`), excluded from diagnostics, and never forwarded to the solver, even though both solvers support it. A clearance is IP-bound, so solving through a different egress than the pass-applied fetch produces an unusable pass.

## What Changes

Forward an explicit proxy route to the solver so the clearance is earned through the same egress IP as the pass-applied source request. Remove the serve rejection, the diagnostic exclusion and the discovery ladder's solver route restriction. Cache clearances by host and proxy route.

FlareSolverr reads the proxy from the request body; Byparr reads it from `X-Proxy-Server`/`X-Proxy-Username`/`X-Proxy-Password` headers. Hobot sends both forms, fills an omitted endpoint port with the scheme default, rejects credentials that cannot be sent unchanged before contacting the solver, and never follows solver redirects.

## Impact

A plain operation may combine a configured proxy route with `request.solver` or deprecated `cloudflare: true`. Browser mode and credentialed browser proxies are unchanged.
