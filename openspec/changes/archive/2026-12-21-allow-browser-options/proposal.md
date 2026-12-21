# Allow OPTIONS in browser discovery

## Why
A browser can ask which methods a server supports before sending a cross-origin request. Rejecting that safe OPTIONS request stops discovery before the actual method is checked.

## What Changes
- Permit browser OPTIONS during URL discovery
- Continue checking each subsequent method independently
- Keep the initial GET and non-browser policy unchanged
