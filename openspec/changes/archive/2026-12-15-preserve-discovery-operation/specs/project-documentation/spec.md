## ADDED Requirements

### Requirement: Preserve the discovered operation in skill guidance
The skill SHALL instruct agents to reuse the complete selected operation when verifying a discovery result, and to stop replay when the URL is redacted or the operation is missing.

#### Scenario: An agent verifies a discovery result
- **WHEN** a result includes a replayable operation
- **THEN** the plan uses the operation mode as its transport and preserves the request headers, route and transport settings

#### Scenario: Discovery removed URL parameters
- **WHEN** `url_redacted` is true even though the report includes an operation
- **THEN** the agent stops because the public URL omits the original query or fragment
