# project-identity Specification

## Purpose

Define stable public names across installation, configuration and source code.

## Requirements

### Requirement: Distribution identity

The project SHALL use Hobot as its display name and github.com/haspadar/hobot as its Go module. The executable, container user and Compose service SHALL use hobot. Project environment variables SHALL use the HOBOT_ prefix. These names SHALL NOT change upstream request behavior.

#### Scenario: Build from a checkout

- **WHEN** a user builds the CLI or runs Docker Compose
- **THEN** the executable and service use hobot and preserve the documented HTTP contract
