## Why
Default discovery hides all progress, leaving an interactive caller unable to see the current operation.

## What Changes
Restore one transient terminal row with proxy count, header capture, attempt number and method, and elapsed time. Clear it before the unchanged concise result. Preserve verbose, redirected and JSON contracts.

## Impact
CLI rendering only; no request, configuration, budget or exit status changes.
