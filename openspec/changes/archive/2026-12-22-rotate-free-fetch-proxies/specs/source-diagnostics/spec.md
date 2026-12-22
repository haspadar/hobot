## MODIFIED Requirements

### Requirement: Ordinary HTTP discovery follows service proxy selection

For a plain HTTP operation without a named proxy, solver or TLS profile, discovery SHALL use the same environment proxy selection as the ordinary service transport, including redirects. The direct route label SHALL indicate the absence of a named proxy. Exported direct operations SHALL include an explicit empty proxy string so replay bypasses automatic rotation. Named proxies SHALL take precedence over environment settings.

#### Scenario: An environment proxy refuses a request

- **WHEN** the default transport selects an environment proxy that returns HTTP 403 while the source would return HTTP 200 directly
- **THEN** plain discovery reports source status 403 and refusal without offering a successful operation

#### Scenario: An environment exclusion applies

- **WHEN** NO_PROXY excludes the source from proxying
- **THEN** ordinary plain discovery and replay in the same environment both contact the source directly
