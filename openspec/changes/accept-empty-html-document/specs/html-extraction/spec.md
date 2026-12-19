## ADDED Requirements

### Requirement: Empty HTML document extraction
Successfully read zero-byte HTML from a final eligible plain response SHALL parse as an empty HTML5 document, consistent with supplied empty HTML in POST /extract. Missing optional sets SHALL return [] and missing optional single values SHALL return null. Required missing values SHALL still fail. Read and content-decoding failures, no-content statuses, upstream failures and XML validation SHALL retain their existing behavior.

#### Scenario: Empty successful listing
- **WHEN** a plain HTTP 200 response has Content-Type text/html; charset=UTF-8 and a successfully read empty body
- **THEN** a listing object with optional URL attributes selected with all returns urls [] and an optional total attribute returns null

#### Scenario: Offline empty listing
- **WHEN** POST /extract receives empty HTML and the same listing schema
- **THEN** it returns the same listing object without network access
