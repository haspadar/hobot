## Implementation

- [x] Reproduce blocked error-page resources in headless and headed Chromium and a separate allowed HTTP request sharing a trace
- [x] Separate refusal classification from request admission while retaining sticky unsafe guards
- [x] Verify refusal reporting and blocked unsafe methods with local fixtures
- [x] Update the discovery reference

## Verification

- [x] Run focused local and Docker browser regression tests
- [x] Complete independent correctness and adversarial reviews and resolve findings
- [x] Archive the reviewed change in the final commit
- [x] Configure make check and make docs-check as the pre-push gate; record CI and runtime results in the completion report
