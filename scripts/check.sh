#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
: "${GOLANGCI_LINT:?Run make check}"

# Remove stale coverage before running checks
rm -rf .coverage
go run -mod=readonly ./cmd/check-go-layout
"$GOLANGCI_LINT" config verify

unformatted=$(
    git ls-files --cached --others --exclude-standard --deduplicate -z -- '*.go' |
        while IFS= read -r -d '' file; do
            if [[ -f "$file" ]]; then
                printf './%s\0' "$file"
            fi
        done |
        xargs -0 gofmt -l
)
if [[ -n "$unformatted" ]]; then
    printf 'Run gofmt on these files:\n%s\n' "$unformatted" >&2
    exit 1
fi

build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
go build -mod=readonly -o "$build/hobot" ./cmd/hobot

"$GOLANGCI_LINT" run ./...
"${TERMINAL_PYTHON:?Run make check}" -B scripts/check-discovery-terminal.py --binary "$build/hobot"
mkdir -p .coverage
go test -mod=readonly -race -shuffle=on -covermode=atomic -coverpkg=./... -coverprofile=.coverage/coverage.out ./...
go tool cover -func=.coverage/coverage.out
go tool cover -html=.coverage/coverage.out -o .coverage/coverage.html

# Both files are required locally and in CI
test -s .coverage/coverage.out
test -s .coverage/coverage.html
