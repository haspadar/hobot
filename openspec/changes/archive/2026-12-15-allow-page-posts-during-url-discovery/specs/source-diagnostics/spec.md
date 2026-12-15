## MODIFIED Requirements

### Requirement: Stop safely without side effects

Explicit `--plan` diagnostics SHALL allow bodyless GET/HEAD requests without retries, block other browser network methods, and stop the entire series after HTTP 401/403 or a detected challenge on the main document. A failure from a subresource (image, script, stylesheet, iframe) or selected nested response SHALL NOT count as a refusal; the decision SHALL be based on the main document response. The solver SHALL NOT be used as a fallback after a refusal

#### Scenario: Protection returned a refusal

- **WHEN** any case receives 401/403 or a challenge on the main document
- **THEN** all remaining cases, including other routes, headers, and the solver, are skipped

#### Scenario: A subresource was refused

- **WHEN** the document returns 2xx, but a subresource (image, script, stylesheet) or iframe returns 401/403 or a challenge
- **THEN** this refusal SHALL NOT count as a case refusal; the decision SHALL be based on the main document response

#### Scenario: A selected nested response was refused

- **WHEN** the document returns 2xx, but a nested response selected through `response_body` returns 401/403 or a challenge
- **THEN** this refusal SHALL NOT stop the series; the refusal decision SHALL be based on the main document response

## ADDED Requirements

### Requirement: Page POST requests during URL discovery

The browser attempt of `diagnose --url` SHALL allow page-initiated POST without address lists, opt-in flags or confirmation, while its initial request remains GET. Other method and child-target guards, refusal handling, cancellation, deadlines and progression SHALL remain unchanged. Other modes SHALL remain unchanged. Help, documentation and skill SHALL warn callers about repeated actions. Request and response content SHALL NOT be logged.

#### Scenario: Rendering requires a page POST

- **WHEN** a URL discovery browser page sends a POST to obtain the desired content
- **THEN** the POST reaches the source and the resulting rendered content can qualify the browser attempt
- **AND** no address list, flag or confirmation is required

#### Scenario: Explicit plans still block POST

- **WHEN** a browser page in `diagnose --plan` initiates a POST
- **THEN** the POST is blocked under the existing unsafe method behavior

#### Scenario: Other browser methods remain blocked

- **WHEN** a URL discovery page initiates a DELETE request
- **THEN** the request is blocked and the browser attempt fails under the existing guard behavior

#### Scenario: Discovery repeats an action

- **WHEN** more than one browser attempt executes a page action
- **THEN** the caller accepts the risk of repeated actions as documented in help, documentation and skill
