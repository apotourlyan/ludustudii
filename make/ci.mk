##@ CI
# Targets only CI runs: which jobs a change needs and whether they passed,
# installing golangci-lint, which the devcontainer also does, and the job
# summaries of the test suites.

.PHONY: ci-jobs ci-gate ci-jobs-test

## ci-jobs: Prints the ci.yml jobs a change needs, into GITHUB_OUTPUT on CI, else to stdout
## ---- CI_BASE is what the change is compared with; without it, every job is needed
ci-jobs:
	@CI_BASE='$(CI_BASE)' scripts/ci-jobs.sh

## ci-gate: Fails unless every ci.yml job passed, or was skipped because the change doesn't need it
## ---- CI_NEEDS is the needs context of the job that runs it, as JSON
# CI_NEEDS is read from the environment only, never expanded by make.
ci-gate:
	@scripts/ci-gate.sh

## ci-jobs-test: Fails if ci-jobs or ci-gate answers a case in its test table unexpectedly, or ci.yml's jobs aren't the ones they know
ci-jobs-test:
	@scripts/ci-jobs-test.sh

.PHONY: ci-lint-install ci-test-summary

## ci-lint-install: Installs golangci-lint at GOLANGCI_LINT_VERSION into $(go env GOPATH)/bin
# The standalone binary keeps lint tooling out of the backend modules.
ci-lint-install:
	curl -sSfL "https://raw.githubusercontent.com/golangci/golangci-lint/$(GOLANGCI_LINT_VERSION)/install.sh" \
		| sh -s -- -b "$$(go env GOPATH)/bin" "$(GOLANGCI_LINT_VERSION)"
	"$$(go env GOPATH)/bin/golangci-lint" version

## ci-test-summary: Renders the test suites' JUnit reports as Markdown, into GITHUB_STEP_SUMMARY on CI, else to stdout
## ---- The reports are written only on CI: CI=true for Vitest and Playwright, GO_JUNIT=1 for the Go tests
ci-test-summary:
	@FRONTEND_DIR='$(FRONTEND_DIR)' FRONTEND_TOOLS_DIR='$(FRONTEND_TOOLS_DIR)' JUNIT_DIR='$(JUNIT_DIR)' \
		scripts/ci-test-summary.sh
