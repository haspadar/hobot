# Show replay commands beside their attempts

## Why
The completed command wall obscures which attempt produced each replay, and headed diagnostic Chromium interrupts desktop work.

## What Changes
- Save each eligible matching HTTP 200 replay when its attempt finishes and show its numbered command immediately below that attempt
- Reuse the same IDs after resize and exit, printing a compact numbered command list with original attempt ordinals and methods
- Default discovery, header capture and new browser replays to headless Chromium; offer explicit headed discovery and retain the actual browser mode in local records
- Preserve legacy headed replay records, output policy, redaction, expiry and independent serve configuration

## Impact
Discovery presentation, diagnostic browser lifecycle, private replay records, PTY regressions and documentation
