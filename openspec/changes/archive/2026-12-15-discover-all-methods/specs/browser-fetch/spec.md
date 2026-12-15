## MODIFIED Requirements

### Requirement: Initial navigation readiness
Browser Operation SHALL accept wait_until with values load and domcontentloaded. Omission SHALL retain load. Other values and use outside browser mode SHALL be rejected. The option SHALL select only the initial GET navigation readiness and SHALL NOT alter step or extraction semantics.

#### Scenario: Hanging subresource
- **WHEN** a main document reaches DOMContentLoaded with a hanging image and wait_until is domcontentloaded
- **THEN** the operation proceeds to steps/extraction and returns the actual document status, headers and current HTML without waiting for load

#### Scenario: Compatible load default
- **WHEN** wait_until is omitted or load
- **THEN** initial navigation retains its existing load readiness

#### Scenario: Redirect and response attribution
- **WHEN** an initial navigation redirects or a later step navigates
- **THEN** readiness belongs to the initial main document loader, and results preserve the existing initial/final document status and header attribution

#### Scenario: Bounded navigation without scenario replay
- **WHEN** attempt_timeout_ms, the overall deadline or cancellation ends navigation or a later step fails
- **THEN** existing timeout and retry_policy safety applies, post-response failures are terminal, and no scenario action is replayed

#### Scenario: Terminal refusals
- **WHEN** the initial response is 401, 403 or has Cf-Mitigated
- **THEN** its status and headers remain terminal and no scenario action runs

#### Scenario: Removed diagnostic plan is rejected
- **WHEN** a caller supplies the removed diagnostic plan option
- **THEN** the command rejects the option before network activity; normal browser Operations still support the selected readiness


### Requirement: Explicit bounded browser settling delay
The service SHALL accept a browser step with action `wait` and integer `duration_ms` from 1 through 30000 inclusive. The step SHALL reject selector and wait_for_response fields and other actions SHALL reject duration_ms. Wait steps SHALL count toward the existing sixteen-step limit and SHALL execute once in sequence on the current page before subsequent steps or extraction.

#### Scenario: Optional sections finish after mandatory content
- **WHEN** a caller requests DOMContentLoaded followed by a wait step
- **THEN** extraction runs after the requested delay even if optional sections are absent

#### Scenario: Shared deadline or cancellation interrupts the wait
- **WHEN** the overall operation deadline or caller cancellation occurs during a wait
- **THEN** the operation stops without running subsequent steps, extracting a partial result or replaying navigation or actions

#### Scenario: Initial refusal skips wait steps
- **WHEN** initial navigation returns 401, 403 or Cf-Mitigated, or diagnostics detects a challenge
- **THEN** existing refusal handling runs before every scenario step

#### Scenario: Removed diagnostic plans are rejected
- **WHEN** a caller supplies the removed diagnostic plan option
- **THEN** the command rejects the option before network activity; normal browser Operations still support wait steps and discovery does not insert them
