## Implementation
- [x] Decode HTML charset without changing raw bodies
- [x] Implement bounded namespace-aware XML/gzip selection with explicit text prefix
- [x] Add synthetic loopback and boundary tests, including 7–8 MiB / 50000-element output limits
- [x] Update reference and OpenAPI
- [x] Implement confirmed bounded source RE2 matches and extend XPath to 1024 bytes
- [x] Run make check and make docs-check; verify final review fixes with targeted race/shuffle tests and lint
- [x] Address BOM, namespaces, gzip-layer and RE2 work-limit review findings
- [ ] Master performs independent review before archive/integration
