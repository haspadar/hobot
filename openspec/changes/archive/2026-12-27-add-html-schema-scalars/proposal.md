# Add scalar HTML selection types

## Why

Element selections currently cannot return counts or booleans. Attribute patterns cannot decode URL query parameters or reliably implement duplicate-key selection. Callers need these generic interpretations in the shared HTML evaluator.

## What Changes

- Add count and exists scalar selection types with explicit empty-set semantics
- Add query_param attribute conversion with decoded last-value selection
- Apply the same bounded contract to offline, plain and browser extraction

## Impact

- Shared HTML schema evaluator, API contract, tests and extraction reference
- Existing types and default fetch results remain unchanged
