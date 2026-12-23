## Implementation

- [x] Reproduce blocked error-page resources in headless and headed Chromium and a separate allowed HTTP request sharing a trace
- [x] Separate refusal classification from request admission while retaining sticky unsafe guards
- [x] Verify refusal reporting and blocked unsafe methods with local fixtures
- [x] Update the discovery reference

## Verification

- [x] Run focused local and Docker browser regression tests
- [ ] Complete independent correctness and adversarial reviews and resolve findings
- [ ] Archive the reviewed change in the final commit
- [ ] Run make check and make docs-check through pre-push, then verify CI and the local runtime
