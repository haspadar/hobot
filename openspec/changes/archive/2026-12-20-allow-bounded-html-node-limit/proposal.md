# Bounded per-operation HTML node limit

## Why
Large static catalogs can exceed the default token limit while remaining within other budgets.

## What Changes
Add html_max_nodes per operation, default 50000, hard maximum 100000, for both tokens and DOM nodes. Keep source, work, depth and output limits unchanged.

## Impact
Offline, plain and browser HTML extraction and public contracts.
