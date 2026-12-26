# Working on Hobot

For questions about using Hobot, start with the [diagnostic skill](skills/hobot/SKILL.md) or [recipe index](examples/). This file covers repository changes.

## Before editing

- Read the relevant [behavioral specifications](openspec/specs/) and [API reference](reference/)
- For new behavior, propose an OpenSpec change first. Keep requirements, examples and implementation in the same pull request
- Write all documentation, CLI help and examples in English

## Code boundaries

- Build the CLI from `./cmd/hobot`. Keep transport and diagnostic code in `internal/hobot` and standalone logic in focused internal packages
- Put tests next to their package and executable recipes under `examples/<recipe>/`
- Keep the client responsible for source-specific parsing and storage
- Keep fetch endpoint selection and HTTP discovery composed through the shared internal discovery implementation; diagnostics must never forward caller headers or add direct fallback
- Preserve the distinction between service errors and upstream status. Test both outcomes with local fixtures
- Keep user configuration, credentials and real target data out of examples

## Verify

- Run `go test ./internal/hobot -run TestName` for a focused check
- Run `make check` for the full Go checks. Use `HOBOT_REQUIRE_CHROME=1 make check` to require browser coverage
- Run `make docs-check` for navigation, examples and OpenSpec
- See [Contributing](CONTRIBUTING.md) for the change lifecycle and CI checks
