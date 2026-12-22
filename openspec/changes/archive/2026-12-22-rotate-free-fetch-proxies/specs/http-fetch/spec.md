## MODIFIED Requirements

### Requirement: Operator-configured proxy routing

The service SHALL accept named endpoints and named round-robin pools from a server-side configuration file. A plain operation SHALL be able to select a configured endpoint or pool by name. The chosen endpoint SHALL remain fixed across the operation, including redirects and eligible retries. An explicit empty proxy string or an empty inventory SHALL preserve the native transport behavior.

#### Scenario: Concurrent operations use separate exits

- **WHEN** two simultaneous operations select a pool with two endpoints and the concurrency limits admit both
- **THEN** the service dispatches the operations through different endpoints without changing the route of either in flight

#### Scenario: Unknown route

- **WHEN** a caller supplies a name absent from the configuration
- **THEN** the service returns HTTP 400 before dispatch

## ADDED Requirements

### Requirement: Automatic allocation of free proxies

When proxy is omitted and endpoints exist, POST /fetch SHALL reserve the next free compatible endpoint in round-robin order by sorted alias across the service. Identical endpoint URLs SHALL share a slot. The selector SHALL skip automatic, named or pooled operations in flight and exclude endpoints with URL credentials for browser mode. It SHALL release reservations on all exit paths.

#### Scenario: Explicit selection remains independent
- **WHEN** a caller supplies a proxy or pool name
- **THEN** normal named selection and concurrency rules still apply and automatic allocation observes the endpoint as busy until all users finish

#### Scenario: Rotate across free endpoints
- **WHEN** three sequential operations omit proxy with two free endpoints
- **THEN** the service selects the first, the second and the first endpoint

#### Scenario: No free compatible endpoint
- **WHEN** all configured compatible endpoints are occupied or none support the requested transport
- **THEN** automatic routing returns HTTP 503 without dispatching a request or falling back to an unconfigured route

#### Scenario: Release on cancellation
- **WHEN** an in-flight operation is cancelled and its fetch returns
- **THEN** the released endpoint is eligible for subsequent operations
