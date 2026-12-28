##@ Project
# Targets that span the areas: help, the gate, the build, the local servers,
# the vulnerability scan, the end-to-end tests and the tool versions check.

.PHONY: help

## help: Lists available targets
# Prints each file's targets under its ##@ heading, in include order.
help:
	@awk '/^##@ /{ printf "%s%s (%s)\n", (n++ ? "\n" : ""), substr($$0, 5), FILENAME; next } \
		/^## /{ print "  " substr($$0, 4) }' $(MAKEFILE_LIST)

.PHONY: check check-static check-commit check-branch

# What check runs, fast to slow. scripts/affected.sh names the same targets;
# affected-test fails when the two disagree.
STATIC_CHECKS := repo-check text-check fe-static-check be-static-check
TEST_SUITES := fe-test-unit fe-test-integration be-test-unit be-test-integration

## check: Runs every static check, unit test and integration test, in order (fast to slow)
## ---- With several clones' devcontainers on one machine, waits while another clone runs its tests
# The script runs each gate it's given with a make of its own, which preserves
# their order and stops on failure, including with -j.
check:
	@MAKE='$(MAKE_COMMAND)' scripts/check.sh $(STATIC_CHECKS) $(TEST_SUITES)

## check-static: Runs every step of check before the test suites
check-static:
	@MAKE='$(MAKE_COMMAND)' scripts/check.sh $(STATIC_CHECKS)

## check-commit: Runs the static checks and unit tests the last commit's files need
# scripts/affected.sh maps the files to them (ADR 0071). check-branch runs
# the other suites, once before a push.
check-commit:
	@gates=$$(scripts/affected.sh commit) && MAKE='$(MAKE_COMMAND)' scripts/check.sh $$gates

BASE ?= origin/main

## check-branch: Runs every check and test suite the branch's files need, the end-to-end tests included; run it before each push
## ---- BASE is what the branch is compared with (default: origin/main), for example BASE=origin/feat/decks for review fixes
check-branch:
	@gates=$$(scripts/affected.sh branch '$(BASE)') && MAKE='$(MAKE_COMMAND)' scripts/check.sh $$gates

.PHONY: build clean

## build: Compiles frontend, outputs assets, and compiles Go binary
build:
	$(MAKE) fe-build
	$(MAKE) be-build

## clean: Deletes build outputs and temporary embed files
clean:
	@echo "==> Cleaning artifacts..."
	rm -rf $(BUILD_DIR)
	rm -rf $(BACKEND_DIR)/tmp
	rm -rf $(SPA_EMBED_DIR)
	rm -f $(SCALAR_EMBED)
	@echo "==> Clean complete."

dev: $(SPA_EMBED_DIR)/index.html $(SCALAR_EMBED)

.PHONY: dev dev-mock

## dev: Runs Vite dev server and Go backend (with Air live-reload) concurrently
## ---- Backend output is also appended to LOG_FILE (default: backend/tmp/app.log)
dev: export LOG_FORMAT := json
dev: export APP_API_DOCS ?= true
dev:
	@LOG_FILE='$(LOG_FILE)' FRONTEND_DIR='$(FRONTEND_DIR)' GO_TOOL='$(GO_TOOL)' scripts/dev.sh

## dev-mock: Runs the Vite dev server with a fake backend in the browser (no Go backend or database)
## ---- Choose seeded data with ?scenario=default|empty|many|failing and add latency with ?delay=<ms>
dev-mock:
	cd $(FRONTEND_DIR) && npm run dev:mock

.PHONY: vuln

## vuln: Checks backend packages, the Go tools and the client app's npm dependencies for known vulnerabilities
# Outside check: they depend on an external vulnerability database (ADR 0020).
vuln: $(SPA_EMBED_DIR)/index.html
	$(GO_TOOL) govulncheck ./...
	$(MAKE) --no-print-directory be-tools-vuln
	$(MAKE) --no-print-directory fe-vuln

.PHONY: test-e2e

## test-e2e: Runs the end-to-end tests: the built binary in Chromium, on a database made for the run (requires DB_TEST_CONNECTION)
## ---- Builds the client app and the binary, creates and migrates the database, and drops it afterwards, also when a test fails
## ---- ARGS passes options to Playwright, for example ARGS='--repeat-each=5'
# ARGS stays unquoted, so the shell splits it into Playwright's arguments.
# MAKE_COMMAND rather than MAKE: make runs a line that names $(MAKE) even
# under make -n, so a dry run would build and run the tests.
test-e2e:
	@MAKE='$(MAKE_COMMAND)' FRONTEND_DIR='$(FRONTEND_DIR)' GO_TOOL='$(GO_TOOL)' MIGRATIONS_DIR='$(MIGRATIONS_DIR)' \
		scripts/test-e2e.sh $(ARGS)

.PHONY: versions-check

## versions-check: Fails if a tool version disagrees with its single source
versions-check:
	@BACKEND_DIR='$(BACKEND_DIR)' FRONTEND_DIR='$(FRONTEND_DIR)' GOLANGCI_LINT_VERSION='$(GOLANGCI_LINT_VERSION)' \
		scripts/versions-check.sh
