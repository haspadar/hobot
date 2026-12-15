## ADDED Requirements

### Requirement: Combined URL body conditions

URL discovery SHALL accept repeated --contains, --not-contains, --matches and --not-matches conditions with AND semantics. Substring checks SHALL be case-sensitive and regular expressions SHALL use Go regexp semantics against the response body. Every discovery method SHALL use these conditions. A mismatch SHALL record content_mismatch and continue discovery. Refusals, empty bodies, route behavior and explicit-plan checks SHALL retain their existing rules.

#### Scenario: Mixed conditions fail

- **WHEN** a nonempty successful response violates multiple conditions
- **THEN** the attempt reports the first violated condition in command-line order as its flag and one-based occurrence within that flag
- **AND** progress, text and the additive JSON attempt field content_check_failed contain only this label, never condition values

#### Scenario: All conditions pass

- **WHEN** every supplied condition matches a nonempty successful response
- **THEN** discovery selects the method and does not execute later candidates

#### Scenario: Invalid conditions

- **WHEN** a condition is empty, a regular expression is invalid, or conditions accompany --plan or --print-config
- **THEN** the command fails before network activity without exposing condition values
