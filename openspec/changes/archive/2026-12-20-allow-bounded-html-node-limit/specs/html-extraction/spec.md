## ADDED Requirements

### Requirement: Bounded HTML node opt-in
Fetch and offline extraction requests SHALL accept html_max_nodes with named html_value results, using 50000 when omitted or zero and allowing integers 1 through 100000. The value SHALL bound both source tokens and parsed DOM nodes for this operation only. Other budgets SHALL remain unchanged. Invalid limits SHALL fail before network activity.

#### Scenario: Larger local catalog
- **WHEN** a caller explicitly requests 75000 nodes for HTML with more than 50000 tokens and fewer than 75000 tokens and DOM nodes
- **THEN** extraction can succeed within all remaining budgets and the default still rejects the same input
