## Why

Callers need ready text and embedded JSON values without transferring markup or executing scripts. Existing text concatenation loses separators and cannot describe a range ending at a later element.

## What Changes

- Add spaced_text with optional CSS exclude and stop_before rules within the current record
- Add json_assignment for a configured dotted identifier followed by a strict JSON value in an inert script element
- Skip inert regular expression arguments after opening parentheses while preserving duplicate and malformed-state rejection
- Share bounds and semantics across offline, plain and browser extraction

## Impact

The schema contract grows without changing existing text or transport defaults. Source-specific identifiers and selectors remain with callers.
