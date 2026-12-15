## Why
A one-off CLI override can silently shorten discovery or omit configured routes.

## What Changes
Diagnose SHALL take budgets, request timeouts and automatic route limits from configuration only. Only the standard user file may override shipped diagnose settings. No path override is accepted. Serve and fetch SHALL retain their existing flags.
