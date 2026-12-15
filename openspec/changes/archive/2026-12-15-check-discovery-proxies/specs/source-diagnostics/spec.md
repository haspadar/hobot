## ADDED Requirements

### Requirement: check-discovery-proxies
With a proxy limit, discovery SHALL probe distinct configured proxy endpoints concurrently within the run budget without contacting the source. It SHALL limit responsive routes in alias order and report skipped aliases separately. When all proxies fail and direct_last permits direct access, only one plain direct attempt SHALL run. Without that permission no direct request is allowed. No limit and explicit plans retain their existing behavior.

#### Scenario: Consumer contract
- **WHEN** all configured proxy endpoints are unreachable and direct_last=true
- **THEN** the report shows the unavailable aliases and one plain direct source attempt, even if the source refuses it
