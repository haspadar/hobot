# configuration Specification

## Purpose

Defines Hobot’s single source of configurable defaults, partial administrative overrides, and explicit operation requirements without changing transport limits or failure handling.

## Requirements

### Requirement: Single source of defaults
The service SHALL read configurable defaults from the shipped `defaults.json` embedded in the binary. For serve and fetch, a partial `--config` SHALL override only the values it specifies, and explicit flags SHALL take final precedence. Zero and false values SHALL be preserved.

#### Scenario: Partial file and flag
- **WHEN** the file changes `host_concurrency` and a flag changes it again
- **THEN** the flag takes precedence and all other values retain their defaults

### Requirement: Shared operation timeouts
The service SHALL apply `request_defaults` in serve and discover before validating an operation. An omitted, null, or zero `timeout_ms` SHALL select the effective default. An omitted or null `idle_timeout_ms` SHALL select the effective plain default; an explicit zero SHALL disable the timer. Browser operations SHALL NOT inherit the plain idle timeout, while an explicitly positive idle timeout SHALL remain invalid.

#### Scenario: Explicitly disable idle timeout
- **WHEN** the administrator sets a positive idle timeout and an operation supplies `idle_timeout_ms=0`
- **THEN** the timer is disabled and the operation retains zero

### Requirement: Bounds and compatibility
The serve command SHALL preserve `--proxy-config` support without `--config`, shipped numeric defaults, and Compose overrides. Discover SHALL try every eligible method within the configured budget and reject incompatible settings before requests. CLI fetch SHALL remain a direct GET with a separate timeout. `--print-config` SHALL NOT expose proxy or solver endpoints.

#### Scenario: Preview without network requests
- **WHEN** the command receives `--print-config`
- **THEN** effective settings are printed with endpoints masked, without starting the service or making a request

### Requirement: Browser binary output limit
The shipped serve.browser_base64_limit SHALL be 104857600 bytes. A partial config and explicit --browser-base64-limit SHALL override it using existing precedence. Nonpositive, invalid and MaxInt64-or-larger values SHALL fail configuration validation. Plain and legacy DOM limits SHALL remain unchanged.

#### Scenario: Explicit administrative override
- **WHEN** a config sets browser_base64_limit=8192 and the CLI sets --browser-base64-limit=16384
- **THEN** browser base64 uses 16384, including proxy routes, without changing ordinary browser results

#### Scenario: Chromium buffering and capacity
- **WHEN** a browser base64 operation runs
- **THEN** Network domain buffers use the effective limit and twice that total where representable, but documentation distinguishes these buffers and post-capture size validation from a hard memory or network-read ceiling

#### Scenario: Large success and small limit
- **WHEN** a source exceeds the old 4 MiB DOM ceiling but fits the configured binary limit
- **THEN** browser base64 can return it intact while a smaller configured limit rejects it without partial output
