## Why

A diagnostic trace currently treats a previously observed refusal as permission to block later requests. This prevents ordinary resources of an error page from loading and rejects an independently permitted HTTP request sharing the trace.

## What Changes

- Separate refusal classification from request admission within an active diagnostic attempt
- Permit subsequent requests that pass the existing method and target guards, while retaining sticky unsafe state
- Preserve refusal outcomes and all existing initial GET, cancellation, deadline and child-target controls

## Impact

Only diagnostic request admission changes. No retries, challenge waits, identity changes, solver changes, timeout changes or /fetch behavior changes are introduced.
