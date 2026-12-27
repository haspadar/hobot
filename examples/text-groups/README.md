# Extract capture groups from saved strings

[Recipes](../README.md) · [Contract and limits](../../reference/extraction.md#offline-string-capture-groups)

Run from the repository root:

```sh
go run ./examples/text-groups
```

The executable posts [literal strings](extract-request.json) to the in-process offline handler and compares the response to [expected JSON](expected.json). It starts no server or browser and makes no network requests

The first source returns its two image path captures. The second keeps its input position as null. Use the same request with `POST /extract` on a running service; there is no need to build HTML around saved strings
