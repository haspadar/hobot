# Remove local replay IDs

## Why

Discovery callers need self-contained Operations and service curl requests, without private records or a second execution interface.

## What Changes

- Remove local replay persistence and fetch --replay
- Present one numbered row per attempt with explicit curl and JSON clipboard actions
- Keep safe Operations and commands in JSON and verbose reports; keep terminal exit concise

## Impact

Existing replay files remain untouched. Ordinary URL fetch, HTTP /fetch and browser mode selection remain unchanged.
