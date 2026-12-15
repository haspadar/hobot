## ADDED Requirements

### Requirement: Factual discovery presentation
Text reports SHALL distinguish successful results from reasons for stopping. A series containing only timeouts SHALL report the timeouts without claiming a content mismatch. Mixed failures SHALL retain their outcome counts. Existing JSON fields and codes SHALL remain unchanged.

#### Scenario: Three timeouts without responses
- **WHEN** all three attempts time out without a source status
- **THEN** text reports three timed-out attempts and does not claim that responses failed content checks

#### Scenario: Success before cancellation
- **WHEN** discovery has a successful result before cancellation or budget exhaustion
- **THEN** text retains the success and separately describes the stopping reason

### Requirement: Narrow terminal discovery report
At 24 columns the interactive report SHALL retain the HTTP status for each completed method. Method labels MAY be shortened, and ordinals and elapsed time MAY be omitted at narrow widths to preserve status and method. Complete replay commands SHALL remain available in permanent scrollback with a visible hint in the report. Resizing SHALL preserve native mouse, keyboard, layout and scrolling behavior.

#### Scenario: Resize completed report
- **WHEN** the report is resized from a wide display to 24 columns
- **THEN** success and refusal HTTP statuses remain visible and the report explains how to obtain full replay commands
