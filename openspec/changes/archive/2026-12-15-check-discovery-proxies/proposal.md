## Why
Unavailable configured proxies can consume the route limit and hide working exits. Probe failures must be distinct from source attempts.

## What Changes
Automatic discovery with a configured proxy limit SHALL probe distinct configured proxy endpoints concurrently within the run budget without contacting the source. It SHALL select up to the configured count of responsive routes in alias order and report skipped aliases separately. When all proxies fail and direct_last permits direct access, only one plain direct attempt SHALL run. Without that permission no direct request is allowed. Direct-only discovery without a limit and explicit plans SHALL remain unaffected.
