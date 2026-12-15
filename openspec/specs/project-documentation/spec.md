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
