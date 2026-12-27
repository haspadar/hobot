## Implementation

- [x] Add bounded, isolated exclude_xpath compilation and evaluation for text and spaced_text
- [x] Test predicates, mixed text, isolation, validation, budgets, cancellation and shared DOM preservation
- [x] Test /extract and /fetch against local fixtures, including browser in Docker
- [x] Update OpenAPI and extraction reference
- [x] Run targeted race tests, make docs-check and OpenAPI validation
- [x] Complete two independent reviews and archive the change in the same PR

The mandatory pre-push gate runs the full make check and make docs-check before publication.
