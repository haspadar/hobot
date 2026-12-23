## Why
Discovery exports currently pin diagnostic defaults and retry suppression in client requests. Header preparation also defaults to a headless identity even when real headed Chromium is available.

## What Changes
- Export portable client operations without inherited request defaults or diagnostic retry suppression, preserving required solver allowances, routes, modes, methods and safe headers
- Prefer actual headed header capture, falling back to headless only for ordinary discovery, independently of browser stages
- Verify exports and real browser identities with local fixtures only

## Impact
Discovery output, clipboard, reports, templates, curl, guides and examples change together. Diagnostic attempts, ordinary fetch serialization and existing report files remain unchanged. Clients inherit ordinary service retries again.
