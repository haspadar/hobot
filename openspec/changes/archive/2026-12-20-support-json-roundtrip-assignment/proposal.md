# Explicit inert JSON roundtrip wrapper

## Why
Strict JSON assignments cannot read a common inert JSON.parse(JSON.stringify(JSON)) carrier.

## What Changes
Add opt-in wrapper json_parse_stringify to json_assignment, preserving the default and rejecting unsupported expressions and ambiguous carriers.

## Impact
Shared HTML evaluator, public reference, OpenAPI and contract tests.
