# html-extraction Specification

## Purpose

Clients can extract structured JSON from supplied HTML, HTTP responses and rendered pages with the same bounded schema, without transferring a second copy of the page.

## Requirements

### Requirement: Shared declarative HTML schema
The service SHALL expose named html_value results with a schema containing CSS selector, all, fields, type, attribute and required options. One Go module SHALL parse each HTML source once and evaluate all schemas relative to their selected elements. Text SHALL normalize whitespace, attributes SHALL remain literal strings, and integers SHALL be strict signed base-ten int64 values. The extractor SHALL NOT execute scripts or access a network.

#### Scenario: Product list
- **WHEN** a caller selects all .product elements with relative name, price, URL and photo fields
- **THEN** the result is an ordered JSON array of objects containing text, integer and attribute values

### Requirement: Missing values and failures
Missing optional single values SHALL become null, missing sets SHALL become empty arrays, and required missing values SHALL fail the whole extraction. Invalid integers and invalid schemas SHALL fail without partial results. A matched empty string SHALL remain an empty string.

#### Scenario: Missing required attribute
- **WHEN** a selected element lacks a required attribute
- **THEN** extraction fails with a result name and field path

### Requirement: Shared network and offline operation
Plain final successful responses excluding HEAD and no-content statuses and final browser HTML after steps SHALL accept named html_value selections. POST /extract SHALL accept html and the same named results without calling a fetcher. Default fetch behavior SHALL remain unchanged. Structured-only responses SHALL omit the source HTML.

#### Scenario: Offline extraction
- **WHEN** a caller supplies HTML and named html_value schemas to /extract
- **THEN** the service returns results without a network or browser dependency

### Requirement: Bounded untrusted input
The service SHALL bound source bytes, DOM nodes/depth, schema size/depth, selector syntax/size, evaluation work and encoded output; evaluation SHALL respect context cancellation. Supported CSS SHALL exclude pseudo-classes to avoid recursive selector evaluation.

#### Scenario: Excessive source
- **WHEN** HTML exceeds the documented source size
- **THEN** extraction fails without returning partial values

### Requirement: XPath element selection
Every html_value schema node SHALL accept xpath as an alternative to its nonempty CSS selector. Both may be mixed across nested fields. Existing all, required, fields, text, attr and int behavior SHALL apply unchanged. Scalar XPath results and selected non-element nodes SHALL fail without partial results.

#### Scenario: Label and sibling templates
- **WHEN** a caller uses //h3[normalize-space(.)="Introduction"]/following-sibling::div[1] or //h1[span[contains(@class,"is_online")]]
- **THEN** the selected elements use XPath predicate and per-context positional semantics

### Requirement: Isolated and bounded XPath evaluation
XPath SHALL share the parsed DOM, work budget and cancellation context with CSS in offline, plain and browser extraction. Each nested record SHALL be an isolated root: absolute paths, parent, ancestor and sibling traversal SHALL NOT inspect outside it. Only a documented bounded function/syntax subset SHALL be accepted, without external resources, variables, namespaces or extension functions.

#### Scenario: Nested parent lookup
- **WHEN** a nested record selects a label and traverses .. to a value within that record
- **THEN** the value is returned but further traversal beyond the record sees no nodes

#### Scenario: Invalid or excessive expression
- **WHEN** an expression is malformed, unsupported or exhausts the shared work budget
- **THEN** the service rejects the schema or fails extraction without partial results

#### Scenario: Explicit unsupported engine behavior
- **WHEN** a caller uses following/preceding axes, or position()/last() in an expression containing a reverse axis
- **THEN** validation rejects the expression instead of returning the engine's known incorrect positional values

#### Scenario: Documented whitespace deviation
- **WHEN** normalize-space evaluates a string containing Unicode whitespace such as NBSP
- **THEN** the engine collapses it and the public contract explicitly distinguishes this from XPath 1.0 XML whitespace

### Requirement: Selected inner HTML
Named html_value schemas SHALL accept inner_html to serialize only selected nodes' children with golang.org/x/net/html. It SHALL preserve markup/whitespace and reject attribute/fields. Existing selection, all, required, null, empty string and nested scope rules SHALL apply in offline, plain and browser modes without implicit source HTML. Rendering SHALL respect shared work, context and output budgets without partial results.

#### Scenario: Preserve paragraph and link markup
- **WHEN** inner_html selects a section containing paragraphs, a link and a br
- **THEN** its JSON string contains serialized child markup, without the section wrapper or neighboring content, using HTML5 serializer escaping and void-element formatting

#### Scenario: Optional and repeated values
- **WHEN** inner_html selects a missing optional element, an empty element or all matching elements
- **THEN** the result is null, an empty string or an ordered array respectively under existing schema rules

#### Scenario: Bounded rendering
- **WHEN** rendering exhausts the shared work/output budget or the context is canceled
- **THEN** extraction fails without returning partial results

#### Scenario: Explicit element and raw-text context
- **WHEN** inner_html has document scope without an element selection
- **THEN** extraction fails, while an empty selector within a selected element remains valid

#### Scenario: Raw-text element children
- **WHEN** inner_html selects a raw-text HTML element such as script or style
- **THEN** its literal child text follows Go HTML serializer namespace rules without extra escaping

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

### Requirement: Direct script JSON selection
The system SHALL select strict JSON from a configured script and JSON pointer, preserve numeric tokens and object/array shape, and reject malformed input before storage.

#### Scenario: Model selection
- **WHEN** a script contains valid JSON with a model object
- **THEN** only the selected object is returned with its numeric types preserved

#### Scenario: Malformed script
- **WHEN** script JSON is malformed
- **THEN** selection fails without replacing stored data

### Requirement: Longer bounded XPath expressions
XPath schemas SHALL accept expressions up to 1024 UTF-8 bytes with existing syntax restrictions, nesting and runtime work limits unchanged.

#### Scenario: Class exclusions
- **WHEN** a supported element path with ancestor/class predicates exceeds 256 bytes but remains within 1024 bytes
- **THEN** validation and evaluation accept it within the existing work budget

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

### Requirement: Empty HTML document extraction
Successfully read zero-byte HTML from a final eligible plain response SHALL parse as an empty HTML5 document, consistent with supplied empty HTML in POST /extract. Missing optional sets SHALL return [] and missing optional single values SHALL return null. Required missing values SHALL still fail. Read and content-decoding failures, no-content statuses, upstream failures and XML validation SHALL retain their existing behavior.

#### Scenario: Empty successful listing
- **WHEN** a plain HTTP 200 response has Content-Type text/html; charset=UTF-8 and a successfully read empty body
- **THEN** a listing object with optional URL attributes selected with all returns urls [] and an optional total attribute returns null

#### Scenario: Offline empty listing
- **WHEN** POST /extract receives empty HTML and the same listing schema
- **THEN** it returns the same listing object without network access

### Requirement: Explicit JSON roundtrip carrier
json_assignment SHALL accept wrapper json_parse_stringify only by explicit opt-in. It SHALL read exactly JSON.parse(JSON.stringify(strict JSON)), allowing ASCII whitespace between tokens, without executing JavaScript. Extra arguments, comments within the wrapper, alternate calls, trailing expressions and repeated assignments SHALL fail. The option SHALL reject other types and unknown values. Default strict JSON behavior and shared bounds SHALL remain unchanged.

#### Scenario: Explicit roundtrip
- **WHEN** a caller explicitly selects the wrapper for context.locationData = JSON.parse(JSON.stringify({"id":1}));
- **THEN** the result is {"id":1} in offline and fetched extraction without execution

#### Scenario: Strict default and ambiguity
- **WHEN** the wrapper option is absent or two assignments occur
- **THEN** the wrapped carrier fails rather than silently accepting state

### Requirement: Explicit let carrier
json_assignment SHALL accept declaration let for a simple identifier only, requiring one strict JSON declarator and a semicolon. Independent code after the semicolon SHALL remain inert; repeated or malformed assignments SHALL fail. Default behavior SHALL remain unchanged.

#### Scenario: Explicit let
- **WHEN** declaration let selects let photos = [{"pfile":"a"}]; run();
- **THEN** the array is returned without executing run

### Requirement: Bounded HTML node opt-in
Fetch and offline extraction requests SHALL accept html_max_nodes with named html_value results, using 50000 when omitted or zero and allowing integers 1 through 100000. The value SHALL bound both source tokens and parsed DOM nodes for this operation only. Other budgets SHALL remain unchanged. Invalid limits SHALL fail before network activity.

#### Scenario: Larger local catalog
- **WHEN** a caller explicitly requests 75000 nodes for HTML with more than 50000 tokens and fewer than 75000 tokens and DOM nodes
- **THEN** extraction can succeed within all remaining budgets and the default still rejects the same input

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

### Requirement: XPath descendant text exclusions

HTML schemas of type text (including the default type) and spaced_text SHALL accept optional exclude_xpath as an alternative to CSS exclude. Both nonempty options together SHALL fail validation. Other types SHALL reject nonempty exclude_xpath. Empty exclusion options SHALL retain existing behavior. Text transformations SHALL run after exclusions.

#### Scenario: Omit a leading plain paragraph

- **WHEN** spaced_text selects an element containing a leading attribute-free p and later bare text and inline nodes, with exclude_xpath ./p[not(@*)][not(preceding-sibling::node()[normalize-space(.)!=""])]
- **THEN** only that leading paragraph subtree is omitted, while later text and inline nodes remain

### Requirement: Isolated XPath exclusions

Each selected element SHALL be an isolated XPath root, including predicates and absolute paths. Only matching strict descendant element subtrees SHALL be omitted; selecting the root itself SHALL NOT omit it. Exclusions SHALL NOT mutate the shared DOM. With stop_before, exclude_xpath SHALL remain scoped to the selected element; existing CSS range behavior SHALL remain unchanged.

#### Scenario: Preserve other fields and records

- **WHEN** one field excludes descendants using XPath and another reads the same elements
- **THEN** the second field sees the original DOM, and exclusion predicates cannot inspect other records or the selected element's ancestors and siblings

#### Scenario: Keep range siblings

- **WHEN** spaced_text uses stop_before and exclude_xpath matching paragraphs
- **THEN** matching paragraphs inside the selected element are omitted but later siblings in the range remain

### Requirement: Shared bounded XPath exclusions

Exclusion SHALL use the existing bounded element-path XPath subset and its 1024 UTF-8 byte limit. Non-element results SHALL fail atomically. Exclusions SHALL share the document work budget and operation cancellation context and preserve output bounds across offline, plain and browser extraction.

#### Scenario: Share endpoint behavior

- **WHEN** the same exclusion schema reads supplied HTML, plain fetched HTML or browser DOM from a local fixture
- **THEN** /extract and /fetch return equivalent extracted values without including the response body

#### Scenario: Stop expensive predicates

- **WHEN** exclusion predicates exhaust the shared work budget or the operation is cancelled
- **THEN** extraction fails without returning partial values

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
