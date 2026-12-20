# Discover confirmed redirect targets

## Why
Earlier transports can fail on the original URL before a later transport discovers an HTTP redirect.

## What Changes
- Resume transport discovery at confirmed final HTTP redirect URLs without repeating completed candidates
- Report redacted initial URLs, response chains and final URLs and replay successful final URLs
- Preserve safety guards, deadlines, cancellation and client configuration

## Impact
Source diagnostics, CLI reference and diagnostic skill
