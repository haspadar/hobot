## Implementation

- [x] Replace terminal input and compact rendering with a safe TreeView presentation and event boundary
- [x] Preserve independent expansion, focus, mouse, keyboard, resize and completion lifecycle
- [x] Prepare replay once and preserve automation, cancellation and terminal restoration
- [x] Update help, reference, recipe and diagnostic skill

## Verification

- [x] Show an early local terminal example before full checks
- [x] Exercise real PTY mouse, keyboard, resize, completion, cancellation and noninteractive modes
- [x] Run focused race checks and both independent Codex review roles
Delivery gates are enforced by the pre-push hook and pull request CI before merge; their results are recorded on the pull request rather than asserted before those commands run.
