## ADDED Requirements

### Requirement: Scalar selection summaries
HTML schemas SHALL accept count and exists. Count SHALL return the number of unique selected matches, or zero when absent. Exists SHALL return whether any match exists. Both SHALL return a scalar and reject all:true, attribute, fields and incompatible transforms. Required empty selections SHALL fail. Existing CSS, XPath and current-scope rules SHALL apply.

#### Scenario: Nested premium record
- **WHEN** exists uses self::*[contains(@class,"corner-premium")] within an object
- **THEN** it returns true for a matching current record and false for a nonmatching record

#### Scenario: Count all unique matches
- **WHEN** count selects a CSS group with repeated matching elements or a missing selector
- **THEN** it returns the deduplicated full count or zero, without requiring all:true

### Requirement: Decoded URL query parameter
HTML schemas SHALL accept query_param with required attribute and param strings of 1 through 128 UTF-8 bytes. Param SHALL be forbidden on other types. URL references SHALL be parsed without resolution or network access. Query names and values SHALL be percent-decoded once with plus interpreted as space; exact case-sensitive decoded-name selection SHALL return the last duplicate value.

#### Scenario: Encoded duplicate parameter
- **WHEN** href contains /item?id=first&amp;%69d=last%2Bvalue+here
- **THEN** query_param with param id returns "last+value here"

#### Scenario: Shared bounded extraction
- **WHEN** these types run through POST /extract or eligible plain/browser POST /fetch
- **THEN** they produce the same values within existing source, work, output and cancellation limits

### Requirement: URL parameter failures and collections
Missing optional elements, attributes or parameters SHALL return null; present empty parameters SHALL return an empty string. Required absence and malformed URLs or query encoding SHALL fail atomically, including malformed unrelated parameters and unescaped semicolons. All SHALL return values in element order with optional missing entries retained as null. Incompatible text/JSON transforms and fields SHALL fail validation.

#### Scenario: Malformed query after valid value
- **WHEN** a selected URL contains id=valid followed by bad=%zz
- **THEN** extraction fails rather than returning a partial decoded value

#### Scenario: Query parameter array
- **WHEN** all selects links with present, missing and empty parameters
- **THEN** the ordered array retains strings, nulls and empty strings respectively
