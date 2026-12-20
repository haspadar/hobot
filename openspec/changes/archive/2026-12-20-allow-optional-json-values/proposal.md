# Optional JSON values

## Why
Mutually exclusive response fields need named extraction from one response without returning the whole source.

## What Changes
Add boolean optional on json_value only. Missing members or out-of-range indices return null when enabled. Invalid JSON, pointer syntax and incompatible traversal remain errors. Strict defaults and budgets remain unchanged.

## Impact
Plain and browser named selections, reference, recipes and OpenAPI.

Browser regex_matches also selects the final serialized html element using the existing bounded matcher, including script, CSS and comment carriers.

Add html_text_paths to json_value and json_script for bounded inert spaced_text conversion of explicitly selected nested strings.
