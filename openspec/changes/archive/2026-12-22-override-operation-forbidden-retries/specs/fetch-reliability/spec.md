## ADDED Requirements

### Requirement: Per-operation forbidden retry budget
POST /fetch SHALL accept optional forbidden_retries as an integer from 0 through 9 counting additional ordinary 403 retries. Omission or null SHALL preserve serve.forbidden_retries; zero SHALL disable recovery for that operation. The override SHALL NOT change service defaults or any existing eligibility, endpoint, exclusion, concurrency or deadline rule.

#### Scenario: Explicit operation budget
- **WHEN** an eligible operation supplies forbidden_retries 4 and enough free unused allowed endpoints exist
- **THEN** it SHALL make at most five ordinary forbidden attempts within the original deadline

#### Scenario: Preserve service budget
- **WHEN** forbidden_retries is omitted or null
- **THEN** the configured service budget SHALL apply

#### Scenario: Invalid budget
- **WHEN** forbidden_retries is outside 0..9 or is not an integer or null
- **THEN** the operation SHALL be rejected before upstream I/O
