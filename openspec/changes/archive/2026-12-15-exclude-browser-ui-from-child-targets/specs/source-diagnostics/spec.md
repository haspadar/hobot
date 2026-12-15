## ADDED Requirements

### Requirement: Internal omnibox UI target exception

Diagnostics SHALL exclude a newly attached target from child_target_blocked only when its type is browser_ui and its URL is exactly chrome://omnibox-popup.top-chrome/omnibox_popup_aim.html. This exception SHALL apply even when WaitingForDebugger is true, without resuming the UI target. Diagnostics SHALL preserve blocking for all other newly attached targets, including pages, popups, workers, unknown types and browser_ui targets with other URLs.

#### Scenario: Chromium attaches its omnibox UI

- **WHEN** a static local HTML diagnostic receives an attached browser_ui target with the exact internal omnibox URL and WaitingForDebugger true
- **THEN** the UI attachment does not cause child_target_blocked and the diagnostic can complete

#### Scenario: A page uses the internal URL

- **WHEN** a newly attached page or unknown target uses the internal omnibox URL
- **THEN** the existing child target guard still blocks it

#### Scenario: Another browser UI URL

- **WHEN** a newly attached browser_ui target has a different URL
- **THEN** the existing child target guard still blocks it
