# Retry ordinary forbidden reads through unused endpoints

## Why
A source may refuse one configured exit while accepting another authorized exit

## What Changes
- Add serve.forbidden_retries (0..9), default 2 additional attempts
- Retry only ordinary 403 for single safe plain GET/HEAD or initial browser GET before actions
- Select a free compatible unused endpoint from automatic routes or the selected pool; preserve pinned routes and explicit client policies
- Preserve deadlines, cancellation, pacing, admission and response data; never fall back to direct

## Impact
Fetch routing, service configuration, local fixture coverage, OpenAPI, examples and reference
