# Align solver clearance egress

## Why
Serve inherits environment proxies for pass-applied requests while managed solvers use direct egress, invalidating IP-bound clearance.

## What Changes
Use direct source connections for solver-protected requests, including redirects, matching discovery and managed solver egress. Preserve ordinary environment proxy behavior and explicit proxy validation. External solvers must share the service's direct public egress.

Passing environment variables into containers is insufficient: browser proxy support differs and host loopback proxy addresses are not container loopback addresses. Proxy-aware solving requires a separately designed end-to-end route contract.

## Impact
Protected requests ignore HTTP_PROXY, HTTPS_PROXY and NO_PROXY. Browser and fingerprint behavior remain unchanged.
