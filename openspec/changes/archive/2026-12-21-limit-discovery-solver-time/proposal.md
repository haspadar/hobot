# Bound solver waits during discovery

## Why
A single diagnostic call can occupy a minute of the shared five-minute budget.

## What Changes
- Limit each discovery solver call to 20 seconds
- Derive the row and replay budgets from the shorter limit
- Leave service configuration and safety stops unchanged
