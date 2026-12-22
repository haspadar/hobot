# Per-operation forbidden retry budget

## Why
Clients need a bounded ordinary 403 retry budget for one operation without changing service defaults

## What Changes
- Add optional forbidden_retries integer 0..9 to POST /fetch
- Preserve server defaults and all existing eligibility and deadline rules

## Impact
- Fetch operation contract, alternate endpoint recovery, documentation and synthetic tests
