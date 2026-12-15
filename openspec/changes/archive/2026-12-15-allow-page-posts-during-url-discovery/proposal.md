## Why

Authorized pages can require a page-initiated POST to render their content. URL discovery currently blocks that browser traffic and cannot discover a working method. The caller accepts the risk of repeated client actions across attempts.

## What Changes

- Allow page-initiated POST requests during the browser attempt of `diagnose --url`, without address lists, flags or confirmation
- Keep the initial request GET, other method and target guards, refusal handling, cancellation and budgets unchanged
- Keep `--plan` restricted to bodyless GET/HEAD and preserve all other modes
- Warn about repeated actions in help, documentation and the diagnostic skill, without logging request or response content
- Cover a real browser POST with a local fixture and retain plan guard coverage
