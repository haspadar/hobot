## ADDED Requirements

### Requirement: Owned browser operation resources
Each browser operation SHALL own its tab, event subscriptions, asynchronous workers and diagnostic cleanup. It SHALL stop these resources before returning without cancelling the shared Chromium process or another operation. Cancellation before startup SHALL NOT allocate a browser.

#### Scenario: Cancel one of two tabs
- **WHEN** concurrent isolated operations run and one caller cancels
- **THEN** that operation releases its resources, the other completes independently and a subsequent operation can use the shared process

#### Scenario: Diagnostic operation ends
- **WHEN** a diagnostic operation succeeds, fails or is cancelled
- **THEN** its browser subscriptions and asynchronous callbacks are stopped before the result is consumed
