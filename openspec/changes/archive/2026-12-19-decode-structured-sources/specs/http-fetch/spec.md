## ADDED Requirements

### Requirement: Decode HTML extraction source
Plain html_value extraction SHALL decode HTML using standard HTTP charset, BOM and meta detection before HTML parsing. Raw and base64 responses SHALL retain their existing byte behavior. Decoded HTML SHALL obey the existing HTML source bound.

#### Scenario: Legacy page
- **WHEN** a loopback response declares ISO-8859-1 in HTTP or meta
- **THEN** extracted text preserves accented characters

### Requirement: Ordered XML text arrays
Plain named xml_value SHALL require xml_schema with a root-relative path of local element names and an optional namespace URI applying to every path component. It SHALL return selected descendant text in document order as an array, without whitespace normalization or URL loading. No match SHALL return an empty array. Optional text_prefix SHALL filter complete texts by a literal case-sensitive prefix before output; oversize output SHALL fail without truncation.

#### Scenario: Compressed sitemap
- **WHEN** a successful response contains a gzip file with a default-namespace sitemap larger than 4 MiB
- **THEN** explicit loc selection returns ordered texts within the existing 16 MiB structured source and 4 MiB named-output bounds

### Requirement: Bounded inert XML
XML extraction SHALL bound decoded source to 16 MiB, depth to 256, tokens to 1000000, path to 32 elements and encoded output to the existing named-result limit. It SHALL observe cancellation, reject directives including DTD, malformed XML and unknown entities, and never resolve external resources. Gzip-file decoding SHALL validate its checksum and apply the decoded source limit.

#### Scenario: Hostile input
- **WHEN** XML includes a DTD or gzip expands beyond the source limit
- **THEN** extraction fails without partial results

### Requirement: Bounded raw text matches
Plain named regex_matches SHALL return all complete non-overlapping RE2 matches over charset-decoded source text in source order. Patterns SHALL be nonempty and at most 1024 bytes, sources at most 16 MiB after charset decoding, matches at most 10000, and encoded named output at most 4 MiB. Excess SHALL fail atomically. No match SHALL return an empty array. Match results SHALL NOT trigger URL requests.

#### Scenario: Inert carriers
- **WHEN** a caller matches image-like strings in markup, scripts and comments
- **THEN** all matches are returned in source order without executing scripts

### Requirement: Explicit XML text trimming
Optional xml_schema.trim_space SHALL default to false. When true it SHALL trim surrounding Unicode whitespace before text_prefix filtering and returning a text value.

#### Scenario: Formatted location
- **WHEN** a selected text surrounds its URL with newlines and spaces and trim_space is true
- **THEN** the trimmed value is filtered by its literal prefix and returned without surrounding whitespace

### Requirement: Unambiguous XML namespaces
XML extraction SHALL accept an optional UTF-8 BOM only at the start of decoded source. It SHALL reject duplicate lexical or expanded attribute names, undeclared namespace prefixes and invalid reserved namespace declarations.

#### Scenario: Encoded gzip file
- **WHEN** HTTP gzip content encoding wraps a gzip file containing BOM-prefixed XML
- **THEN** both independent gzip layers are decoded and selected texts are returned

#### Scenario: Namespace ambiguity
- **WHEN** two attribute prefixes resolve to the same expanded name or an element prefix is undeclared
- **THEN** extraction fails without partial results

### Requirement: Bounded RE2 search work
Before searching, the extractor SHALL reject patterns compiling to more than 4096 RE2 instructions or a cost of (decoded source bytes + 1) multiplied by compiled instruction count exceeding 16777216. It SHALL reject anchors, word boundaries and patterns capable of empty matches.

#### Scenario: Costly repeat
- **WHEN** a caller supplies [ab]{1000}c against 65536 ASCII a bytes
- **THEN** extraction rejects the compiled work cost before running the search

### Requirement: Cumulative cancellable RE2 work
The extractor SHALL charge every rune read, including lookahead, EOF and repeated suffix reads, times the instruction count against a shared 16777216-unit budget. It SHALL check cancellation on every read and after search, without background goroutines. Reader errors SHALL fail atomically even if the engine returns a provisional match.

#### Scenario: Repeated suffix work
- **WHEN** a caller supplies a*z|a against 8192 ASCII a bytes
- **THEN** the cumulative search budget fails atomically

### Requirement: Text subtree exclusion
Optional exclude CSS selectors SHALL apply to text as well as spaced_text, omitting matching descendant subtrees inside the selected node while preserving text concatenation and existing whitespace normalization. Defaults SHALL remain unchanged. stop_before SHALL remain restricted to spaced_text.

#### Scenario: Excluded inline chrome
- **WHEN** text selects a p containing foo, a span.x containing drop, and b containing bar, with exclude .x
- **THEN** the result is foobar
