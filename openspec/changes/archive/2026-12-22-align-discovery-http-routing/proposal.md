## Why

Plain discovery can report a match over a direct connection while the same operation sent to the service reaches an environment proxy and receives a refusal.

## What Changes

- Use the ordinary service transport's environment proxy policy for plain discovery without a named route
- Preserve explicit routes and the existing rules for solver, fingerprint and browser transports

## Impact

Plain discovery can now send requests through the configured environment proxy. Replay requires matching environments.
