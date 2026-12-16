# Ready text and embedded JSON

Run `go run ./examples/ready-values` from the repository root. This executable calls offline `/extract` with synthetic HTML only. No browser, external URL or fetcher is configured

The description begins inside nested containers and continues into a sibling until a section boundary. The schema excludes advertising and separates inline/block text. A separate schema reads a strict JSON assignment without executing its script. Selectors and assignment identifiers belong to the caller

See the [contract](../../reference/extraction.md#ready-text-and-inert-json-assignments)

The assignment schemas use `search_all:true` to skip an earlier comment-only candidate. A malformed candidate or repeated assignment fails instead of selecting the first valid carrier

Send the complete [offline request](extract-request.json) to `POST /extract`; expect the complete [response](expected.json). Both files are used by the executable and the request is included in OpenAPI validation
