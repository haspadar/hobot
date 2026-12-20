## ADDED Requirements

### Requirement: Final DOM regex matches
Browser named regex_matches SHALL apply the existing bounded RE2 matcher to UTF-8 serialized final html element outerHTML, including scripts, styles and comments inside that element. It SHALL reject selector and from and preserve plain pattern validation, cancellation, source, work, match and aggregate output bounds. It SHALL NOT fetch matched URLs.

#### Scenario: Gallery carriers
- **WHEN** final DOM includes matching addresses in script, style and comment carriers
- **THEN** matches are returned in DOM serialization order without another request
