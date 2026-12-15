# Improve discovery terminal output

## Why

Operators need to see every attempt and distinguish source refusal, mismatch and transport failure without verbose logs. The default terminal display currently erases each attempt.

## What Changes

- Show compact colored stage summaries and aligned numbered attempt verdicts by default in interactive terminals
- Count only eligible routes and methods, updating the remaining total after a proxy becomes unavailable
- Toggle safe details in place with `d`, retain cancellation and restore terminal state without waiting after completion
- Print safe `/fetch` replay commands for matching HTTP 200 attempts
- Preserve verbosity flags, structured JSON and control-free redirected output

## Impact

- Affects only diagnostic presentation, CLI help and documentation
- Uses local fixtures for verification; does not change request ordering or eligibility

## Local replay refinement

Human terminal output will use `hobot fetch --replay <id>` instead of long curl commands. Safe matching HTTP 200 Operations will be stored atomically under a private user configuration subdirectory, expire after seven days and be validated before replay. Replay executes the Operation locally with trusted diagnostic configuration, preserving method, headers, route and request bounds. JSON remains self-contained without creating local records.
