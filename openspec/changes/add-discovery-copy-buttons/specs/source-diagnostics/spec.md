## MODIFIED Requirements

### Requirement: Explicit safe clipboard actions

For eligible matching HTTP 200 attempts, the terminal clipboard SHALL receive curl only via c or Copy curl and compact Operation JSON only via j or Copy JSON. Both SHALL come from the same safe exported Operation used by JSON and verbose reports. Redacted URLs and unsafe or hidden data SHALL NOT be copyable. Expanded details SHALL wrap escaped curl and pretty JSON without truncation. NO_COLOR and native selection SHALL remain supported.

#### Scenario: Copy a successful attempt
- **WHEN** an operator selects a safe matching HTTP 200 attempt and presses c or j
- **THEN** the clipboard receives its actual service curl or Operation JSON respectively without creating a local record

#### Scenario: Resizing while inspecting an attempt
- **WHEN** the selected detail line is rewrapped after a width change
- **THEN** the same attempt remains selected and its copy actions still target that attempt

#### Scenario: No implicit clipboard writes
- **WHEN** discovery updates, resizes, expands or exits
- **THEN** it does not write the clipboard

#### Scenario: Inspect or copy without shortcuts
- **WHEN** an operator expands an eligible attempt
- **THEN** Copy curl and Copy JSON SHALL be available by click or Enter without opening either payload
- **AND** curl and JSON SHALL start collapsed and expand independently without clipboard writes
