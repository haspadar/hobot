## Why
Ordinary discovery depends on unrelated services occupying fixed host ports. Hobot must own both solver dependencies without changing source interaction algorithms.

## What Changes
- Resolve explicit managed solver aliases to separate pinned Docker containers on dynamically allocated loopback ports
- Start dependencies automatically when used, verify ownership and readiness, and preserve explicit external endpoints and disabling
- Provide dependency preparation, inspection and stopping commands

## Impact
Docker is required for managed dependencies; existing external endpoints remain supported
