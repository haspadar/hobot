## ADDED Requirements

### Requirement: Positional discovery URL

The primary discovery command SHALL be `hobot discover <url> [options]`. Options SHALL be accepted before and after the single positional URL while preserving option-value association and repeated content-condition order. `--url <url>` and `--url=<url>` SHALL remain supported as alternative forms. Missing targets, multiple targets, repeated URL flags and mixing positional and named targets SHALL fail before requests without printing supplied values. Both forms SHALL retain HTTP(S) URL validation and rejection of credentials and secret parameters. Unknown and removed options SHALL fail regardless of their position without exposing values. Fetch methods, progress and reporting SHALL remain unchanged.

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
