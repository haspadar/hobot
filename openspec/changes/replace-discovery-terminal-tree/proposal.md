# Discovery terminal tree

## Why

The compact display cannot inspect independent stages with a mouse and discards the interactive report on completion. Hand-written terminal input and screen control obscure lifecycle ownership.

## What Changes

- Replace the compact display with a tview TreeView and tcell lifecycle in a focused presentation package
- Publish diagnostic progress through an observer and pass only safe display data to the presentation
- Keep completed reports interactive until q/Esc, with --auto-exit for unattended interactive use and one replay preparation shared with scrollback
- Preserve noninteractive output, verbosity, cancellation, exit codes, redaction and network guards

## Impact

CLI terminal behavior, diagnostic progress boundary, local fixtures and discovery documentation
