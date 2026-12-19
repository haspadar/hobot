## ADDED Requirements

### Requirement: Selected text patterns
The schema SHALL accept optional RE2 pattern on text, attr and spaced_text with anchors allowed. Group SHALL default to zero (the complete first match); positive indices SHALL select captures starting at one. Absent matches and nonparticipating captures SHALL return null for singles and SHALL be omitted with all. Empty participating captures SHALL remain empty strings.

#### Scenario: Capture identifier
- **WHEN** an attribute contains /item/17 and pattern /item/([0-9]+) selects group 1
- **THEN** the value is "17" in offline and fetched extraction

### Requirement: Explicit text line breaks
Text schemas SHALL accept br_newline:true to convert each nonexcluded br to a newline while concatenating other inline content. Ordinary source whitespace SHALL normalize within each line. Without the option existing text normalization SHALL remain unchanged. Other types SHALL reject br_newline:true.

#### Scenario: Excluded furniture
- **WHEN** text selects A<b>B</b><br>C<span class="skip">noise</span> with br_newline and exclude .skip
- **THEN** the value is "AB\nC"

### Requirement: Single text collection transforms
Single text SHALL accept a nonempty literal split delimiter up to 128 bytes after pattern and optional remove_pattern. remove_pattern SHALL also accept single spaced_text and SHALL replace all RE2 matches with one literal space. Split SHALL preserve empty parts and return [] on missing selection or pattern mismatch. Collections SHALL be bounded to 10000 items with atomic failures and shared pattern work limits.

#### Scenario: Split cleaned capture
- **WHEN** a single text capture is cleaned with remove_pattern and split by a literal comma
- **THEN** the ordered resulting strings include empty parts without executing any scripts

### Requirement: Text range after heading
Text SHALL accept stop_before to start traversal after the selected subtree and stop before the first later matching element within the current record. With stop_before, br_newline SHALL emit newlines at paragraph boundaries and br; without stop_before only br SHALL emit newlines while other inline content remains concatenated.

#### Scenario: Heading range
- **WHEN** a text schema selects h2 and stops before h2,hr
- **THEN** only subsequent content up to that boundary is returned

### Requirement: Explicit whitespace preservation
Text SHALL accept preserve_whitespace:true to retain source whitespace exactly after entity decoding and exclusion, without trimming. It SHALL combine with br_newline, pattern and ranges and SHALL reject incompatible types.

#### Scenario: Literal spaces and NBSP
- **WHEN** text preserves whitespace with br_newline on A followed by two spaces, B, br, C and NBSP
- **THEN** all original spaces and NBSP remain and br becomes a newline

### Requirement: Inert script pattern selection
Explicitly selected script text SHALL be readable with pattern for either the first match or match_all. Without pattern ordinary text SHALL continue to exclude script subtrees.

#### Scenario: Single script capture
- **WHEN** a caller supplies pattern and group for a selected script
- **THEN** only the selected first capture is returned without execution

### Requirement: Bounded transformation validation
Invalid patterns, incompatible options and invalid group indices SHALL fail validation. Matching SHALL share cancellable work limits. Text with pattern SHALL preserve internal TAB/LF and trim surrounding whitespace unless preserve_whitespace is enabled.

#### Scenario: Invalid capture
- **WHEN** a capture index exceeds the pattern capture count
- **THEN** validation fails before extraction

### Requirement: All matches in a single text
match_all with pattern SHALL collect all nonoverlapping complete matches or participating captures, including inert raw text from an explicitly selected script. It SHALL reject all, split and remove_pattern combinations.

#### Scenario: Script image names
- **WHEN** a pattern captures image names from one script with match_all
- **THEN** the ordered captures are returned without script execution
