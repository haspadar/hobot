# Send an Operation from Go

Start the [local service](../../README.md#quick-start) with compatible routes and solvers. From the repository root, save one trusted Operation as `operation.json` using `j` in discovery, or select it from a completed report with jq. For example, for an authorized read-only URL and a known content marker:

```sh
hobot discover "$URL" --contains "$MARKER" --json > report.json
jq -e 'first(.attempts[] | select(.outcome == "success" and .source_status == 200 and .command and .command != "" and .operation) | .operation)' report.json > operation.json
go run ./examples/fetch-go < operation.json
```

Check each exit code before continuing. Review the chosen route and request before use. A missing command can indicate redaction. Never infer hidden values or execute shell text from a report.

[main.go](main.go) sends the original JSON once to the local service at `http://127.0.0.1:3030/fetch`. It checks both HTTP statuses and writes the complete successful response envelope to stdout. The example buffers trusted, small inputs and responses. In an application, reuse a client, set the context deadline above the Operation budget and check the returned content. Keep approved Operations private and reuse them directly without running discovery on each request.
