# Structured HTML from the same schema

Run from the repository root with Go. No separately running Hobot instance or external source is needed

```sh
go run ./examples/html-extraction
```

The supported external interface is HTTP. `internal/htmlextract` is a repository-internal Go package: its direct call in this recipe only demonstrates reuse from inside this checkout, not an importable external SDK.

The executable checks direct Go extraction, offline `POST /extract` with no fetchers configured, and plain `/fetch` against a synthetic loopback page. It verifies both product records, integer prices, literal relative URLs, missing optional photo as null and the absence of a repeated body. The second product deliberately lacks an image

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
  -d '{"html":"<article class=product><h2>Pear</h2><i class=price>17</i><a href=/pear>Buy</a><img src=pear.jpg></article>","results":{"products":{"type":"html_value","schema":{"selector":".product","all":true,"type":"object","fields":{"name":{"selector":"h2"},"price":{"selector":".price","type":"int"},"url":{"selector":"a","type":"attr","attribute":"href"},"photo":{"selector":"img","type":"attr","attribute":"src"}}}}}}'
```

Expected response

```json
{"results":{"products":[{"name":"Pear","photo":"pear.jpg","price":17,"url":"/pear"}]}}
```

For `/fetch`, replace `html` with `request:{"url":"http://127.0.0.1:8081/products"}` and keep results unchanged. Add `mode:"browser"` and appropriate steps only if rendering is needed. A successful fetch adds upstream status and headers alongside results

Selectors are relative to the matched record. Omit a field selector to read the record itself. Default type is text; use object with fields for nested records, `all:true` for sets, attr plus attribute for literal attributes, and int for strict signed decimal int64. A missing optional single is null, an absent set is [], and a present empty string remains empty. `required:true` rejects absence. Invalid integers always fail the whole extraction

The Go module parses one HTML5 tree per source and does not execute scripts, resolve URLs or access the network. Browser navigation retains its normal behavior before the snapshot. See the [complete API contract, supported CSS subset, error codes and resource bounds](../../README.md#structured-html-extraction), and the [agent workflow](../../SCENARIOS.md#extract-structured-html-without-returning-the-source-again)
