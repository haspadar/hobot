# Keep the final discovery JSON portable

## Why
A client needs the selected method and target without inheriting the diagnostic machine's proxy, captured headers or time limits.

## What Changes
- Print a minimal request in the interactive summary
- Keep the tested operation in the private report and store a separate template when the URL is redacted
- Preserve selection, machine output and per-attempt copy actions
