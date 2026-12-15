# Simplify discovery output policy

## Why
Configuration callbacks currently run twice, nested solver objects escape duplicate checks, and dictionary aliases inherit inappropriate case folding. Help and discovery summaries also disagree across output modes, while narrow terminals hide HTTP status.

## What Changes
- Apply explicit CLI values once after resolving defaults, file overrides and environment
- Validate all JSON objects and arrays recursively, distinguishing struct fields from dictionary names
- Handle help uniformly and separate discovery stop reasons from successful results
- Share outcome descriptions and named output settings across discovery renderers
- Preserve statuses at narrow widths and expose complete replay commands after exit

## Impact
Configuration parsing and CLI presentation change without altering JSON report fields, transport construction, retry rules, operations or browser resource ownership
