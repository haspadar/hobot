## Why

Discovery always needs one target, so requiring a named URL option adds unnecessary syntax

## What Changes

- Make `hobot discover <url> [options]` the primary form and accept options before or after the address
- Retain `--url <url>` and `--url=<url>` for compatibility while rejecting duplicate targets and mixed forms
- Preserve URL validation, secret redaction, informational commands and rejection of removed options
- Update help, reference, executable recipes and the agent skill

## Impact

Only discovery argument parsing and its documentation change. Fetch methods, live progress, configuration and HTTP contracts retain their behavior
