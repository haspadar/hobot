## ADDED Requirements

### Requirement: Continue URL discovery after browser guards

URL discovery SHALL retain unsafe_method_blocked and child_target_blocked as unsuccessful attempt outcomes and SHALL continue through the remaining eligible routes until success, budget expiry, cancellation or exhaustion. A guarded attempt SHALL NOT select a method or export an Operation. Exhaustion without success SHALL report no_match. Browser method and child-target protections, explicit --plan behavior, route selection and other stopping conditions SHALL remain unchanged.

#### Scenario: Blocked proxy attempt precedes direct success

- **WHEN** a browser attempt through a selected proxy triggers a method or child-target guard and a later permitted direct browser route returns matching content
- **THEN** the blocked attempt remains visible with its guard outcome and the later browser route is selected successfully
- **AND** a DELETE blocked by the method guard never reaches the local fixture

#### Scenario: All remaining browser routes are blocked

- **WHEN** every remaining eligible browser attempt triggers a method or child-target guard within the shared budget
- **THEN** all blocked outcomes remain visible, no method or Operation is selected and discovery ends with no_match
