## ADDED Requirements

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
