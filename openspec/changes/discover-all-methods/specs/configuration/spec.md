## MODIFIED Requirements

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


