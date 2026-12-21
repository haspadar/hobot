# Contributing to Hobot

## Architecture

`FetchHandler` validates each operation and applies its deadline. The `Fetcher` interface connects it to the plain HTTP and Chromium implementations. Contract tests use a fake fetcher; browser integration tests exercise Chromium. Hobot builds from `./cmd/hobot`. Its CLI entry point stays in `cmd/hobot/main.go`, fetch and diagnostic implementation lives in `internal/hobot`, and the independent JSON Pointer parser lives in `internal/jsonpointer`. Keep tests alongside their package and runnable Go recipes in `examples/<recipe>/`.

`go run ./cmd/check-go-layout`, also run by `make check`, checks tracked and non-ignored untracked Go files and reports files outside those source locations. The checker itself lives in `cmd/check-go-layout` and reads package declarations regardless of build tags. Command and example directories use `package main`. Implementation packages under `internal/` use named, importable packages.

The shared bounded HTML schema evaluator lives in [`internal/htmlextract`](internal/htmlextract/); transport adapters and the offline HTTP endpoint use the same parsed-document API

## Checks

Run the project checks with:

```sh
make check
```

This verifies Go source placement, formatting, lint, build, static analysis, and tests with the race detector and randomized test order; it also reports coverage. The first run installs golangci-lint 2.16.0 under `.tools/` and needs network access for the tool and Go dependencies. Browser tests use Chrome/Chromium when available and skip if none is found. To require browser integration tests locally:

```sh
HOBOT_REQUIRE_CHROME=1 make check
```

`make check` also runs `scripts/check-discovery-terminal.py` against the built CLI and loopback fixtures, checking real mouse clicks (including fast clicks), wheel, keyboard, resize, active rows, skipping, automatic exit and the latest report, Ctrl+C/SIGTERM, terminal restoration, NO_COLOR, single replay preparation, JSON, verbosity, background jobs and redirected stdin. `make check` installs the pinned pyte terminal emulator in `.tools/terminal` for screen assertions. This uses Python 3.11+ and Chromium; without Chromium it skips unless `HOBOT_REQUIRE_CHROME=1` is set

Coverage reports are written to `.coverage/coverage.out` and `.coverage/coverage.html`; there is no coverage threshold. GitHub Actions runs `make check` on pull requests and pushes to `main` on `ubuntu-24.04`, with Chrome installed and `HOBOT_REQUIRE_CHROME=1`.

The container CI job runs Hadolint, validates Compose, builds the image, and exercises both transports against a local fixture. To lint locally, run `hadolint Dockerfile` and `docker compose config --quiet`.

CI also checks reachable Go vulnerabilities with `govulncheck` and scans new commits for secrets with Gitleaks. Trivy scans the built image and uploads a `trivy` artifact for high and critical vulnerabilities. Trivy findings are report-only while the baseline is reviewed.

## Check the scenarios locally

```sh
HOBOT_REQUIRE_CHROME=1 go test -count=1 -run 'TestPlainRetryOptionDelayed503|TestRetryOption|TestPlainHeadersAcrossRedirects|TestBrowserUserAgentMatchesNetworkAndPage|TestBrowserRejectsUnsupportedHeaders|TestPlainBase64|TestPlainExtractsFromLargeJSONResponse|TestBrowserExtractsJSONFromHiddenElement|TestBrowserRunsClickAndReturnsAjaxBody' ./internal/hobot
```

The tests use local pages and JSON endpoints, including documents larger than 4 MiB. Header fixtures inspect actual network headers and page JavaScript; they do not call external sites.

## Change a contract

Use Python 3.11+ and Node.js 24 with npm for documentation checks. Run `make docs-check` from the repository root. The Makefile pins the OpenSpec CLI version.

1. Read the current [requirements](openspec/specs/) for the affected behavior
2. Before implementation, create `openspec/changes/<name>/` with a proposal, tasks and specification deltas. Describe observable outcomes in English
3. Update the [reference](reference/), [recipes](examples/) and [OpenAPI document](openapi.yaml) with the code. Keep the OpenAPI file in JSON-compatible YAML for the Go tests
4. Run `make check docs-check`. The tests decode published requests, exercise offline extraction and run the discovery recipes
5. After review, mark verified tasks complete and run `openspec archive <name> --yes`. Commit the updated specs and archive in the same pull request

CI validates OpenAPI and its examples. To repeat that check locally, install `openapi-spec-validator==0.9.0` and `jsonschema==4.26.0` in an isolated Python environment and run `python3 scripts/check-openapi.py`.
