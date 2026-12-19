# Accept empty successful HTML responses

## Why
Plain HTML charset detection rejects a successfully read empty response with EOF before the HTML parser can construct its empty document.

## What Changes
- Parse successfully read empty HTML as an empty HTML5 document in plain extraction, consistent with offline extraction
- Preserve required fields, read failures, no-content statuses, upstream failures and gzip/XML validation

## Impact
No public API changes
