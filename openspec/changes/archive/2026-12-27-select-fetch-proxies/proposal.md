# Select fetch proxy endpoints

## Why
Callers need a bounded endpoint set or safe HTTP discovery reused across paths without exposing request credentials during diagnostics.

## What Changes
- Add mutually exclusive `proxies` and `discover` selectors alongside the existing `proxy` field
- Reuse HTTP discovery internally with all configured endpoints and no direct route for safe single plain GET operations
- Cache matching endpoints by origin and conditions with bounded retention, coalesced fills, cancellation and generation-safe 403 exclusion
- Preserve normal fetch results, admission and retry limits; document the contract and local regressions

## Impact
- Affects POST /fetch validation, route reservation, ordinary forbidden recovery and HTTP discovery composition
- Leaves POST /discover and requests without the new fields unchanged
