# renovate: datasource=go depName=github.com/golangci/golangci-lint/v2
GOLANGCI_LINT_VERSION := v2.16.0
# renovate: datasource=npm depName=@fission-ai/openspec
OPENSPEC_VERSION := 2.3.0
LINTER := $(CURDIR)/.tools/$(GOLANGCI_LINT_VERSION)/golangci-lint

.PHONY: check tools install-hooks docs-check openspec-check

TERMINAL_PYTHON := $(CURDIR)/.tools/terminal/bin/python3

.DEFAULT_GOAL := check

.tools/terminal/.installed: scripts/requirements-terminal.txt
	python3 -m venv .tools/terminal
	$(TERMINAL_PYTHON) -m pip install -r scripts/requirements-terminal.txt
	touch "$@"

check: tools .tools/terminal/.installed
	GOLANGCI_LINT="$(LINTER)" TERMINAL_PYTHON="$(TERMINAL_PYTHON)" ./scripts/check.sh

tools: $(LINTER)

$(LINTER):
	mkdir -p "$(@D)"
	GOBIN="$(@D)" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

install-hooks:
	@git cat-file -e refs/heads/main:.githooks/pre-push || { echo 'Merge Git hooks into main first'; exit 1; }
	git config --local core.hooksPath .githooks

docs-check: openspec-check
	python3 -B scripts/check-docs.py

openspec-check:
	test -f openspec/config.yaml
	OPENSPEC_TELEMETRY=0 npx --yes --package @fission-ai/openspec@$(OPENSPEC_VERSION) -- openspec validate --all --strict
