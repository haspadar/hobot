# Remove implicit solver retries from discovery

## Why
A silent endpoint consumes 61 seconds of a shared five-minute diagnostic budget when the service retry policy is inherited.

## What Changes
- Default discovery to a single call per solver row
- Allow explicit opt-in to the previous retry count with diagnose.solver_attempts
- Keep the serving policy separate and derive replay deadlines from the diagnostic policy
