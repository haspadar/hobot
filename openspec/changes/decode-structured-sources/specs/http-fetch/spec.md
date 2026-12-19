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
