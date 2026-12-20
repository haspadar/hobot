# Read values from an HTTP JSON endpoint

[Request body](request.json)

```sh
curl --json @examples/http-json/request.json http://127.0.0.1:3030/fetch
```

If `/items/0` is an object and `/total` is a number, `results.first` is an object and `results.total` is a number. For a request chain, the source is the body of the final response. A final redirect, HTTP error, HEAD response, or 204/205 response retains the single-result response shape so callers can inspect the status and body. JSON extraction accepts identity and gzip content encoding.

[Optional alternative fields](optional-request.json) select data and errors from one response. Missing fields return null; invalid JSON and incompatible traversal fail. The default remains strict

Browser gallery selection uses `{"type":"regex_matches","pattern":"https://example[.]com/images/[a-z]+[.]jpg"}` inside named results. It searches final DOM serialization, retaining ordered occurrences in scripts, styles and comments inside the html element
