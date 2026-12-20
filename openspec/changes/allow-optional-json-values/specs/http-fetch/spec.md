## ADDED Requirements

### Requirement: Optional named JSON values
Named json_value selections SHALL accept boolean optional, default false. Only absent object members and out-of-range canonical array indices SHALL yield null when true. Invalid source JSON, duplicate keys, invalid pointer syntax, noncanonical array indices and traversal through scalars SHALL remain errors. Other selection types SHALL reject optional, including false. Existing bounds and atomic failures SHALL remain unchanged in both transports.

#### Scenario: Alternative response fields
- **WHEN** one response contains data but no errors and both named pointers are optional
- **THEN** data is returned and errors is null without another request or a response body copy

#### Scenario: Strict default
- **WHEN** a missing pointer omits optional or sets it false
- **THEN** extraction fails without partial values

### Requirement: Selected embedded HTML text
Named json_value and HTML json_script SHALL accept html_text_paths relative to the selected value, with RFC6901 tokens and * for array elements only. Missing paths and null SHALL remain unchanged; non-null leaves SHALL be strings and incompatible traversal SHALL fail. HTML SHALL be inertly parsed using spaced_text semantics. Other JSON fields and numeric precision SHALL be preserved.

#### Scenario: Nested descriptions
- **WHEN** selected JSON contains HTML strings in a profile and review array and html_text_paths selects only those leaves
- **THEN** only those strings become spaced text and missing/null fields remain unchanged

### Requirement: Embedded HTML transformation budgets
Paths SHALL be bounded to 16 unique entries, 1024 bytes and 32 tokens each. Each transformation SHALL bound traversal to 100000 visits, 1024 strings, aggregate HTML to 4 MiB, 50000 DOM nodes and 2000000 HTML work units. Existing HTML depth, cancellation and output bounds SHALL remain effective.

#### Scenario: Oversized transformation
- **WHEN** selected fragments exceed a cumulative budget
- **THEN** extraction fails atomically without partial named values
