# Select discovery transports and proxy routes

## Why
Operators need to examine ordinary HTTP routes without starting solvers or running the full transport ladder, and see the actual selected route names and captured headers in the terminal.

## What Changes
- Add a run-local `--transport http` selection while preserving the complete default ladder
- Accept proxy limit zero for all responsive distinct endpoints and a run-local `--proxy-limit` override
- Show selected proxy names and portable headers as visible child rows, with safe width-aware folds and named attempt routes

## Impact
Discovery CLI, diagnostic configuration validation, route planning, terminal presentation, local fixture tests, reference and executable discovery recipe. No service fetch contract changes
