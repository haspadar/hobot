## ADDED Requirements

### Requirement: Unambiguous configuration documents
Configuration validation SHALL recursively reject null values and duplicate object fields, including objects inside arrays. Struct field names SHALL compare case-insensitively as in Go JSON decoding. Proxy and pool dictionary names SHALL compare case-sensitively, with exact duplicate names rejected. Errors SHALL NOT disclose values. The same rules SHALL apply to legacy proxy files.

#### Scenario: Solver object in an array
- **WHEN** a solver array element repeats name or URL, or contains null
- **THEN** configuration loading fails before network activity

#### Scenario: Distinct dictionary aliases
- **WHEN** proxies contains East and east with distinct endpoints
- **THEN** both names remain distinct, while repeated East or SERVE and serve are rejected

### Requirement: Single application of explicit flags
The CLI SHALL resolve bundled defaults, file overrides and supported environment overrides before applying explicit flags exactly once. Repeated conditions SHALL preserve their original order and per-flag numbering.

#### Scenario: Repeated content conditions
- **WHEN** discover receives matches, contains and another matches condition
- **THEN** exactly three conditions exist, in command-line order, numbered once per flag

#### Scenario: Override precedence
- **WHEN** a bundled, file, environment and explicit CLI value all specify a serve setting
- **THEN** the CLI value wins, followed by environment, file and bundled defaults

### Requirement: Successful help requests
Run SHALL return success for -h and --help on serve, fetch and discover without starting work. Unknown flags SHALL remain errors.

#### Scenario: Serve help
- **WHEN** serve receives --help
- **THEN** usage is printed and the process exits with status zero
