# Read a response

1. Check the service HTTP status. For a service error, read `error` and stop
2. For `/fetch`, inspect the upstream `status` before consuming data. Classify refusals even when the API returned 200
3. If `body_error` is present, discard the incomplete body
4. Check the expected content, shape and required fields. A successful response can still be the wrong page

| Service status | Next step |
| --- | --- |
| 400 | Check JSON, supported fields and operation combinations |
| 413 | Check input size before resubmitting |
| 422 on `/extract` | Inspect the supplied document, selectors, required fields and work limits |
| 502 | Inspect the upstream transport and any fetched extraction failure |
| 503 | Check concurrency and configured availability limits |
| 504 | Compare the operation deadline with the network and browser steps |

See [HTTP response shapes](http.md#result-contract), [offline extraction](extraction.md) and [retry rules](reliability.md).
