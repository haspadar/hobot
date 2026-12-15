## ADDED Requirements

### Requirement: Repeatable operation preparation
Preparing an operation SHALL produce one ordered execution request list without changing input request fields. Validation, JSON serialization, diagnostic export and replay SHALL remain repeatable and preserve explicit idle zero, retry false and empty retry error selections. Existing request-versus-requests validation SHALL remain unchanged.

#### Scenario: Prepare and serialize twice
- **WHEN** a single request or request chain is validated, prepared and serialized repeatedly
- **THEN** the input remains unchanged and each roundtrip preserves its accepted wire form and retry behavior

#### Scenario: Explicit zero and empty selection
- **WHEN** an operation explicitly disables idle timeout, legacy retries or retryable errors
- **THEN** export and replay preserve these selections rather than restoring defaults
