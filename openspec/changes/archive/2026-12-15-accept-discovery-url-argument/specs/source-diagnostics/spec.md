## ADDED Requirements

### Requirement: Positional discovery URL

The primary form SHALL be `hobot discover <url> [options]`, with options before or after one URL and option-value association and content-condition order preserved. `--url <url>` and `--url=<url>` SHALL remain alternatives. Missing, extra, repeated, mixed or invalid targets and unknown or removed options SHALL fail before requests without exposing values. Existing URL validation, redaction, methods and progress SHALL remain unchanged.

#### Scenario: Options surround the address

- **WHEN** a caller supplies `hobot discover -v <url> --contains marker --json`
- **THEN** discovery uses that target and applies every option in order

#### Scenario: Legacy address option

- **WHEN** a caller supplies exactly one `--url <url>` or `--url=<url>` without a positional address
- **THEN** discovery uses the same validation and behavior as the positional form

#### Scenario: Ambiguous or unsafe targets

- **WHEN** a caller supplies extra addresses, repeated URL flags, mixed forms, credentials, secret parameters or an invalid URL
- **THEN** discovery fails before requests without printing supplied values

#### Scenario: Missing target

- **WHEN** a caller starts discovery without any target
- **THEN** the command fails with guidance to the positional form and help

#### Scenario: Informational invocation

- **WHEN** a caller requests `--help` or `--print-config` without an address
- **THEN** the command succeeds without requests and configuration remains redacted
- **AND** content checks cannot accompany `--print-config`

#### Scenario: Removed option after the address

- **WHEN** a caller supplies a removed or unknown option after the positional address
- **THEN** the command fails before requests without exposing option values
