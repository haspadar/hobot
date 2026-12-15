# project-documentation Specification

## Purpose

Define the repository structure and contributor checks for a standalone public checkout.

## Requirements

### Requirement: Validate published requirements

The project SHALL check OpenSpec in strict mode with a pinned CLI and fail on inconsistent specifications.

#### Scenario: An invalid requirement is added

- **WHEN** a contributor runs make docs-check with an invalid specification
- **THEN** the command exits unsuccessfully

### Requirement: Go source layout

The Hobot executable SHALL build from `cmd/hobot`, with its entry point in `cmd/hobot/main.go`. Private implementation packages SHALL live under `internal/`, with tests alongside their packages. Executable Go recipes SHALL live in their own directories under `examples/`.

#### Scenario: An executable recipe is added

- **WHEN** a contributor adds a Go recipe
- **THEN** the recipe declares package main and has its own directory under examples

### Requirement: Enforcement of Go source layout

The repository checker at `cmd/check-go-layout/main.go` SHALL reject misplaced tracked and non-ignored untracked Go files and enforce package main for commands and executable recipes. Package declarations SHALL be checked regardless of build tags.

#### Scenario: An agent adds a Go file in the repository root

- **WHEN** a contributor adds a non-ignored Go source file in the repository root
- **THEN** the local and CI checks reject the file and report the supported locations

### Requirement: guide-hobot-integrations
Public documentation and CLI help SHALL be English. The README SHALL lead to runnable examples, topic references, OpenAPI and an installable diagnostic and documentation skill. Repository instructions SHALL contain only public development guidance. Checks SHALL detect broken navigation, example drift and missing skill resources.

#### Scenario: Consumer contract
- **WHEN** an agent has only an installed Hobot skill
- **THEN** it can form a request or compare explicit diagnostic cases and check the response without private files

### Requirement: publish-english-specifications
All published documentation SHALL use English. The repository SHALL version current OpenSpec requirements and new change archives alongside code and validate them without a local wiki.

#### Scenario: Consumer contract
- **WHEN** a contributor checks out this repository
- **THEN** make docs-check validates the published requirements and guide links without private files

### Requirement: Preserve the discovered operation in skill guidance
The skill SHALL instruct agents to reuse the complete selected operation when verifying a discovery result, and to stop replay when the URL is redacted or the operation is missing.

#### Scenario: An agent verifies a discovery result
- **WHEN** a result includes a replayable operation
- **THEN** the plan uses the operation mode as its transport and preserves the request headers, route and transport settings

#### Scenario: Discovery removed URL parameters
- **WHEN** `url_redacted` is true even though the report includes an operation
- **THEN** the agent stops because the public URL omits the original query or fragment
