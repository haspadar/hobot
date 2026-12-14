# Structured HTML with mixed CSS and XPath

Run from the repository root with Go. No separately running Hobot instance or external source is needed

```sh
go run ./examples/html-extraction
```

The supported external interface is HTTP. `internal/htmlextract` is a repository-internal Go package: its direct call in this recipe only demonstrates reuse from inside this checkout, not an importable external SDK.

The executable checks direct Go extraction, offline `POST /extract` with no fetchers configured, and plain `/fetch` against a synthetic loopback page. It selects product records and URL/photo fields with CSS, names with relative XPath, and integer prices by finding the Price label and navigating through `..` to its value. It checks every interface against the independent [expected response](expected.json), including both records, literal relative URLs, missing optional photo as null and no repeated body. The second product deliberately lacks an image

With local Chrome or Chromium installed, also verify the final browser DOM after a wait step with the identical schema

```sh
go run ./examples/html-extraction --browser
```

The example owns and closes its loopback servers, browser and transports. Its tiny image is embedded as a data URL; resource URLs are not followed by the extractor

[results.json](results.json) contains the reusable named selections; [products.html](products.html) is the supplied/fetched document. Wrap the selections in an operation with `request` for `/fetch`, or in `{"html":"...","results":{...}}` for `/extract`. Both require JSON content type

For a running service, this complete offline request can be sent without any target server or browser

```sh
curl -sS http://127.0.0.1:3030/extract \
  -H 'Content-Type: application/json' \
  --data-binary @examples/html-extraction/extract-request.json
```

The full request is [extract-request.json](extract-request.json); the complete expected response is [expected.json](expected.json). Its compact shape is

```json
{"results":{"products":[{"name":"Pear","photo":"data:image/gif;base64,...","price":17,"url":"/pear"},{"name":"Fig","photo":null,"price":23,"url":"/fig"}]}}
```

The data URL above is abbreviated only for readability; the executable checks the complete fixture exactly

For `/fetch`, replace `html` with `request:{"url":"http://127.0.0.1:8081/products"}` and keep results unchanged. Add `mode:"browser"` and appropriate steps only if rendering is needed. A successful fetch adds upstream status and headers alongside results

CSS selectors and XPath paths are relative to the matched record. A nested record is an isolated XPath root: absolute paths, `..` and sibling/ancestor axes cannot inspect outside it. Omit a field selector to read the record itself. Default type is text; use object with fields for nested records, `all:true` for sets, attr plus attribute for literal attributes, and int for strict signed decimal int64. A missing optional single is null, an absent set is [], and a present empty string remains empty. `required:true` rejects absence. Invalid integers always fail the whole extraction

The Go module parses one HTML5 tree per source and does not execute scripts, resolve URLs or access the network. Browser navigation retains its normal behavior before the snapshot. See the [complete API contract, supported CSS and XPath subsets, error codes and resource bounds](../../README.md#structured-html-extraction), and the [agent workflow](../../SCENARIOS.md#extract-structured-html-without-returning-the-source-again)

See the [XPath subset](../../README.md#xpath-element-selection) before translating expressions. Only element paths are accepted; use schema types for attributes and integers. General `following`/`preceding`, unions, namespaces, outer grouping/scalars and extension functions are rejected. Reverse axes cannot combine with `position()`/`last()`; numeric `[1]` is supported. `normalize-space()` collapses Unicode whitespace, an explicit deviation from XPath 1.0 XML whitespace
