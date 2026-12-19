# Selected text transformations

## Why
Clients need bounded capture selection and explicit line breaks without source-specific code in Hobot.

## What Changes
- Add RE2 pattern and capture group selection to text, attr and spaced_text
- Add opt-in br_newline to text, compatible with exclude
- Preserve existing defaults and share behavior across extraction transports

## Impact
HTML schema evaluator, API documentation and synthetic examples
