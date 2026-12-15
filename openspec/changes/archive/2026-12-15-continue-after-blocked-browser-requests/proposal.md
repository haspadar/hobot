## Why

A browser method or child-target guard currently stops URL discovery before remaining permitted routes can succeed. A blocked attempt must remain unsuccessful without ending the search.

## What Changes

- Record unsafe_method_blocked and child_target_blocked as failed URL discovery attempts and continue with remaining eligible routes
- Preserve browser guards, explicit plans, route selection and all other stopping conditions
- Verify blocked DELETE requests never reach a local fixture, direct browser success follows a blocked proxy attempt, and exhausted routes report no_match
