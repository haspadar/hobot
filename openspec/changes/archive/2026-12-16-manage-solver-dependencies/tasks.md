## Implementation
- [x] Add managed dependency lifecycle and explicit configuration aliases
- [x] Cover isolation, disabling, failures and local real services
- [x] Update documentation and verify focused infrastructure scenarios
- [x] Address both master reviews and integrate the merged solver timeout contract
- [x] Archive the reviewed contract in the implementation PR

- [x] Verify Compose discovery against both real sidecars on a local cookie fixture
- [x] Select only the Hobot image for container smoke and image scanning

- [x] Reproduce and stabilize queued PTY redraw snapshots without weakening terminal assertions

- [x] Preserve terminal deadlines under continuous output and wait for complete proxy rows

- [x] Prepare missing pinned sidecar images before the container smoke
- [x] Keep native service startup independent of Docker and verify managed first use

The required pre-push gate runs the complete `make check docs-check` before publication
