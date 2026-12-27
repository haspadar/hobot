## ADDED Requirements

### Requirement: Offline string capture groups

POST /extract SHALL accept texts as an ordered array of strings instead of html, with 1 through 8 named regex_groups selections containing a required RE2 pattern. Each selection SHALL compile once per request and return one entry per input: captures 1 through n from its first match in capture order, or null when no match exists. Patterns without capture groups SHALL fail validation.

#### Scenario: Saved image links

- **WHEN** texts contains /img/12/ab.jpg and other and parts uses pattern /([0-9]+)/([^/]+)\.jpg$
- **THEN** results.parts is [["12","ab"],null]

### Requirement: Literal string matching

String mode SHALL preserve whitespace, entities, Unicode and literal URL text without synthetic HTML, network access or browser work. Nonparticipating optional captures SHALL be null and participating empty captures SHALL be empty strings. Anchors and empty matches SHALL be supported. An empty texts array SHALL return empty arrays.

#### Scenario: Optional and empty captures

- **WHEN** the first match contains a nonparticipating optional group and a participating empty group
- **THEN** their entries are null and "" respectively without dropping input positions

### Requirement: Isolated string mode validation

String mode SHALL reject HTML selections and nonzero html_max_nodes, mixed html and texts, null or nonstring inputs, incompatible selection options, unknown fields, invalid patterns and invalid names. regex_groups SHALL be rejected by /fetch and by HTML extraction. Validation SHALL precede matching and failures SHALL be atomic.

#### Scenario: Wrong source mode

- **WHEN** a caller supplies both html and texts or asks /fetch for regex_groups
- **THEN** validation fails without invoking a fetcher

### Requirement: Shared offline string resource limits

String mode SHALL share extraction concurrency admission, the 8 MiB request cap, 30 second deadline, 4 MiB aggregate source and named output limits. It SHALL accept at most 10000 input strings, patterns up to 1024 UTF-8 bytes and 4096 compiled instructions. Matching SHALL observe request cancellation.

#### Scenario: Source or output exhausted

- **WHEN** aggregate source bytes exceed 4 MiB or aggregate encoded named values exceed 4 MiB
- **THEN** extraction fails without returning partial named values

### Requirement: Aggregate string matching work

String mode SHALL reserve at most 16777216 conservative matching work units across all strings and selections, charging (source UTF-8 bytes + 1) times compiled instruction count times two for each input and named result. Runtime matching SHALL also bound reader work and reject provisional matches after reader errors.

#### Scenario: Aggregate work exhausted

- **WHEN** the sum of conservative work exceeds the matching budget
- **THEN** extraction fails without returning partial named values
