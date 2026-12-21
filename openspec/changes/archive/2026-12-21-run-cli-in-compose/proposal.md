## Why
A native CLI and a service running in Docker can use different browsers and configurations. A visible host browser can also take focus away from the operator

## What Changes
- Execute the host launcher inside the running Compose service and keep solver lifecycle operations on the host
- Share the service configuration and expose a dedicated report directory without mounting the host temporary root
- Verify redirected CLI output and both browser launch modes in Docker

## Impact
The Compose launcher requires a running local Compose stack. Standalone binaries remain supported
