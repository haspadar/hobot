# Tiered discovery text output

## Why

Default discovery output obscures the result with preparation details, proxy aliases and replay commands. Users need a concise result and explicit options for investigation.

## What Changes

- Make default text show the proxy count and matching methods or stop reason
- Add `-v` for attempt progress and `-vv` for existing safe full details
- Apply levels to terminals and redirected output while preserving JSON, exit status, discovery execution and rejection of removed plan mode

## Impact

Only discovery text presentation and its documentation change. No network behavior or machine-readable schema changes.
