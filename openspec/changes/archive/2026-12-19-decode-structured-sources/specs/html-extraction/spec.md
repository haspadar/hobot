## ADDED Requirements

### Requirement: Longer bounded XPath expressions
XPath schemas SHALL accept expressions up to 1024 UTF-8 bytes with existing syntax restrictions, nesting and runtime work limits unchanged.

#### Scenario: Class exclusions
- **WHEN** a supported element path with ancestor/class predicates exceeds 256 bytes but remains within 1024 bytes
- **THEN** validation and evaluation accept it within the existing work budget
