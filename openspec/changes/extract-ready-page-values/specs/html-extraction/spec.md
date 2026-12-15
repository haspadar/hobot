## ADDED Requirements

### Requirement: Ready text ranges
Schemas SHALL accept spaced_text, inserting whitespace at element boundaries and excluding script/style/template subtrees. Optional exclude and stop_before CSS selectors SHALL omit matching subtrees and end the range before the first matching element after the selected start

#### Scenario: Description across siblings
- **WHEN** a caller selects a description with stop_before and exclude rules
- **THEN** text includes later sibling content until the first boundary, excludes configured furniture and preserves word separators

### Requirement: Text range scope
With stop_before, traversal SHALL continue after the selected subtree within the current record only; without it traversal SHALL remain in the selected subtree. Earlier matches SHALL NOT terminate the range. Entities SHALL be decoded once by the DOM parser

#### Scenario: No later boundary
- **WHEN** no matching boundary exists after the start
- **THEN** traversal ends at the current record root, which is the document end at document scope

#### Scenario: Adjacent records
- **WHEN** two nested records contain description starts but lack later boundaries
- **THEN** their texts remain separate without reading the next record

### Requirement: Inert JSON assignments
Schemas SHALL accept json_assignment with a configured ASCII dotted identifier in assignment. The selected element SHALL be script. The extractor SHALL recognize exactly one top-level standalone semicolon-separated assignment, skipping strings/templates/comments and rejecting repeated assignments including malformed duplicates. It SHALL decode one strict JSON value; no JavaScript SHALL execute

#### Scenario: Page state
- **WHEN** a script assigns a JSON object with nested arrays and escaped strings to the configured identifier
- **THEN** the result is that typed JSON value, without script source or execution

#### Scenario: Unsupported syntax
- **WHEN** a statement uses newline-only separation, ambiguous slash/division operators, interpolated templates, malformed JSON, non-JSON object literals or an unsupported suffix
- **THEN** extraction fails rather than interpreting JavaScript

#### Scenario: Inert regular expression argument
- **WHEN** the carrier also contains a regular expression literal immediately after an opening parenthesis, with optional whitespace or comments
- **THEN** the extractor skips the literal including escaped characters and character classes without recognizing assignments or statement boundaries inside it
- **AND** malformed literals, ambiguous slash positions and actual duplicate assignments still fail

#### Scenario: Nested assignment decoy
- **WHEN** assignment-looking text follows a semicolon inside unmatched parentheses, brackets or braces
- **THEN** extraction fails rather than treating it as a top-level statement
- **AND** mismatched or unclosed delimiters fail

#### Scenario: Accepted suffixes
- **WHEN** the decoded JSON value ends at whitespace, semicolon or logical-OR suffix
- **THEN** the suffix remains inert and the JSON value is returned

### Requirement: Selected assignment properties
Optional pointer SHALL reuse RFC 6901 selection. Optional value_type SHALL constrain the selected JSON type, and items_type SHALL constrain every array item when value_type is array. Missing paths or wrong types SHALL fail

#### Scenario: Only requested properties
- **WHEN** a caller selects name and gallery pointers with string and array/object constraints
- **THEN** unused state is omitted and an empty object cannot masquerade as an empty gallery array

### Requirement: Bounded ready values
The new conversions SHALL respect existing schema, source, work, output and context limits in all extraction modes. Options SHALL be rejected on incompatible types

#### Scenario: Invalid options
- **WHEN** assignment is supplied for text or stop_before is supplied for json_assignment
- **THEN** schema validation fails

### Requirement: Search assignment carriers
Optional search_all on json_assignment SHALL search all selected script candidates for exactly one assignment, skipping only absent assignments. Malformed or repeated assignments SHALL fail, including duplicates across scripts. search_all SHALL reject all:true and incompatible types

#### Scenario: Comment before actual carrier
- **WHEN** the first candidate only comments on the configured identifier and the next contains its JSON assignment
- **THEN** the assignment is selected without returning script source

#### Scenario: Malformed second carrier
- **WHEN** a valid carrier is followed by a malformed or duplicate assignment in another script
- **THEN** extraction fails rather than silently accepting the first value
