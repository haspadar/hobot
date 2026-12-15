## MODIFIED Requirements

### Requirement: The solver obtains a clearance
The solver SHALL pass the Cloudflare challenge for the supplied URL and return cookies joined into one string and a User-Agent. Failures SHALL expose stable reasons without target URLs or arbitrary solver refusal text, preserving wrapped error identity internally.

#### Scenario: The solver returned a clearance
- **WHEN** the solver is given a URL protected by Cloudflare
- **THEN** it returns cookies as a name=value string and a User-Agent

#### Scenario: The solver refused the request
- **WHEN** the solver cannot pass the challenge
- **THEN** the call returns a stable solver refusal reason without the URL or solver-provided text
