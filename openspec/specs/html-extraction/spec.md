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
