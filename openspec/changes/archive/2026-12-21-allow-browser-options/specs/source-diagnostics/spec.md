## ADDED Requirements

### Requirement: Browser OPTIONS in URL discovery
URL discovery SHALL permit browser OPTIONS requests, including CORS preflights. It SHALL independently check each following request without expanding the initial GET or non-browser method policy.

#### Scenario: Safe preflight
- **WHEN** a page requests a cross-origin GET requiring a preflight
- **THEN** the browser may send OPTIONS and the permitted GET

#### Scenario: Preflight does not authorize a write
- **WHEN** the server permits DELETE in a preflight response
- **THEN** discovery blocks the DELETE before transmission and reports unsafe_method_blocked
