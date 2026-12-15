## Why

A successful source response can contain several required markers or unwanted fallback content. URL discovery needs composable body checks without exposing their values in reports.

## What Changes

- Allow repeated --contains, --not-contains, --matches and --not-matches in URL discovery with AND semantics
- Evaluate case-sensitive substrings and Go regular expressions against every method's response body
- Report the first failing condition in command-line order by flag and one-based occurrence, without its value
- Reject empty conditions, invalid expressions and combinations with --plan or --print-config before network activity
- Preserve refusal, empty-body, route and explicit-plan behavior
