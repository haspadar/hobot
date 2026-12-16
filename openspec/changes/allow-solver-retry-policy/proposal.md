# Allow solver-backed plain retry policies

## Why
Named solvers supply cached clearance credentials for plain requests, which still need bounded retries for transient upstream failures.

## What Changes
- Allow named solver aliases with eligible plain retry policies
- Preserve legacy cloudflare and browser solver restrictions

## Impact
Validation, local regression tests and public HTTP documentation
