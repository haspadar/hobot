## Why

CSS exclusions cannot express content-sensitive descendant rules while retaining surrounding bare text and inline elements. Callers need bounded XPath exclusions without moving source-specific parsing into Hobot.

## What Changes

- Add optional exclude_xpath for text and spaced_text, mutually exclusive with nonempty exclude
- Evaluate exclusions inside each selected element using the existing bounded XPath engine and shared cancellation/work limits
- Preserve the parsed DOM and other fields; omit only matching descendant element subtrees before text transformations
- Publish the contract and cover offline, plain and browser extraction with local fixtures

## Impact

Affects HTMLSchema, the shared HTML evaluator, /extract and /fetch. Existing schemas retain their behavior.
