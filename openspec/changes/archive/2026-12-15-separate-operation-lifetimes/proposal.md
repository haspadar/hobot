# Separate operation preparation and browser lifetimes

## Why
Validation currently mutates the wire request into incompatible request forms. Browser operation cleanup is spread across transport and diagnostic callers.

## What Changes
- Prepare execution requests without modifying the input operation or losing JSON presence
- Keep validation, serialization, diagnostic export and replay repeatable
- Give each browser operation ownership of its tab, listeners, workers and cleanup while retaining a shared browser process
- Clarify the plain binary download recipe and link the browser bytes recipe

## Impact
Preserve HTTP request schemas and Fetcher signatures. Changes affect internal preparation and browser lifecycle, with local fixture regressions.
