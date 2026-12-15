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

The Go module parses one HTML5 tree per source and does not execute scripts, resolve URLs or access the network. Browser navigation retains its normal behavior before the snapshot. See the [complete API contract, supported CSS and XPath subsets, error codes and resource bounds](../../reference/extraction.md#structured-html-extraction), and the [agent workflow](#extract-structured-html-without-returning-the-source-again)

See the [XPath subset](../../reference/extraction.md#xpath-element-selection) before translating expressions. Only element paths are accepted; use schema types for attributes and integers. General `following`/`preceding`, unions, namespaces, outer grouping/scalars and extension functions are rejected. Reverse axes cannot combine with `position()`/`last()`; numeric `[1]` is supported. `normalize-space()` collapses Unicode whitespace, an explicit deviation from XPath 1.0 XML whitespace

## Extract structured HTML without returning the source again

Use the [complete schema contract](../../reference/extraction.md#structured-html-extraction) and [executable mixed CSS/XPath recipe](../../examples/html-extraction/) with its [offline request](../../examples/html-extraction/extract-request.json) and [expected response](../../examples/html-extraction/expected.json). Plain fetch and final browser DOM after `steps` use identical Go extraction semantics

```json
{"request":{"url":"http://127.0.0.1:8081/products"},"results":{"products":{"type":"html_value","schema":{"selector":".product","all":true,"type":"object","fields":{"name":{"selector":"h2"},"price":{"selector":".price","type":"int"},"url":{"selector":"a","type":"attr","attribute":"href"},"photo":{"selector":"img","type":"attr","attribute":"src"}}}}}}
```

For browser rendering, add `"mode":"browser"` and appropriate `steps` to that operation. For existing HTML, call `POST /extract` with `{"html":"...","results":{...same named selections...}}`; omit request, mode and steps entirely. Do not fetch a URL just to process a supplied document

- Use `all:true` for sets and `type:"object"` plus `fields` for records; each field selector is relative to its record
- Omit a selector to read the current record itself, for example its `href` attribute
- Missing optional single values are null, absent sets are [], present empty strings remain empty; `required:true` turns absence into an error
- `int` is strict signed decimal int64; remove donor-specific units or normalize prices in the caller, outside Hobot
- URLs and attributes stay literal; the extractor never follows links, loads images or runs script content
- Do not use pseudo-classes or CSS escapes; use class, ID, type, attribute selectors, combinators and comma groups within the documented bounds
- `html_value` is named-only, without `pointer`, `from` or a selection-level selector; put selectors inside schema
- Structured-only success omits body; inspect `results`, and check service HTTP code and upstream status before reading fetched values
- Offline success contains only results; bad input/schema is 400, oversized source/request is 413, extraction failure is 422, capacity refusal is 503
- One invalid required field or integer aborts every named result; do not consume partial values

## Select HTML by labels or sibling relationships with XPath

Use `xpath` at the schema level as an alternative to CSS `selector`; mix them across fields. The [XPath contract and restrictions](../../reference/extraction.md#xpath-element-selection) apply equally to offline, plain and browser extraction

```json
{"html":"<article><h3>Introduction</h3><div>Hello</div></article>","results":{"intro":{"type":"html_value","schema":{"xpath":"//h3[normalize-space(.)=\"Introduction\"]/following-sibling::div[1]","required":true}}}}
```

POST this JSON to `/extract`; expect `{"results":{"intro":"Hello"}}`. For `/fetch`, replace `html` with `request:{"url":"http://127.0.0.1:8081/page"}` and keep results unchanged; add `mode:"browser"` only for rendering. Use the [executable synthetic CSS+XPath example](../../examples/html-extraction/) to check all three interfaces locally

- Nested XPath paths operate inside the current record; `..` can find a label's containing row but cannot leave the record
- Use `type:"attr",attribute:"href"` or `type:"int"` after selecting elements
- Keep XPath within 256 bytes and the documented function/axis subset; do not send unions, namespace queries, scalar outer expressions, `following` or `preceding` axes
- Reverse axes cannot combine with `position()` or `last()`; numeric sibling predicates such as `[1]` are supported
- `normalize-space()` uses Unicode whitespace in this engine; do not rely on exact XPath 1.0 NBSP behavior
- No schema evaluates code or loads external resources; donor-specific normalization remains in the caller
