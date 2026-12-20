## ADDED Requirements

### Requirement: Discover confirmed HTTP redirect targets
Discovery SHALL resume transport search at a confirmed final HTTP redirect URL, including earlier candidates tried only on the original URL. It SHALL test each method, solver and route at most once per URL. Existing safety guards, limits and stops SHALL remain enforced. It SHALL NOT infer URLs or edit client configuration. Successful replays SHALL use the tested final URL. Reports SHALL show redacted initial URLs, response chains and final URLs.

#### Scenario: Later transport discovers a redirect
- **WHEN** a later method completes an HTTP redirect chain to a new URL
- **THEN** eligible earlier methods are tested on that URL without repeating candidates already tested there

#### Scenario: Redirect fails
- **WHEN** a redirect chain errors or loops
- **THEN** discovery does not adopt an unconfirmed final URL

#### Scenario: An earlier target already succeeded
- **WHEN** a later method confirms a redirect to a new target after an earlier success
- **THEN** previous-target attempts remain in history as superseded without replay operations or commands
- **AND** the selected method, operation and completion hints describe only the current target
