# Explicit request solver selection

## Why
Discovery exports must reproduce the selected solver in one service.

## What Changes
- Add configured request solver aliases, reject conflicts and unknown aliases
- Isolate clearance caches and shared work by host and solver
- Export aliases in discovery JSON and curl; accept legacy cloudflare input
