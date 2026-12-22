## Why

Callers that omit the route currently bypass the service proxy inventory. The service can distribute independent operations fairly without requiring each caller to track active proxies.

## What Changes

- Rotate requests that omit proxy across free compatible endpoints in the server configuration
- Account for in-flight named and pooled operations when determining availability
- Preserve explicit transport selection for direct discovery replay

## Impact

**BREAKING** An omitted proxy selects an available endpoint when proxies are configured. Send an empty string for the previous transport behavior. Configured proxies must be trusted for automatically routed traffic. Saturation returns HTTP 503. Discovery probing and CLI fetch behavior stay unchanged.
