##@ Miscellaneous
# The repository's own checks: which checks a change needs, pull request
# titles, the shell scripts and the width of prose and comments.

.PHONY: repo-check text-check

## repo-check: Runs the checks of the repository's own scripts
# The tool versions are be-static-check's, which runs whenever this does.
repo-check:
	$(MAKE) affected-test
	$(MAKE) ci-jobs-test
	$(MAKE) pr-title-check-test
	$(MAKE) scripts-lint

## text-check: Runs the checks of prose and comments, which read every file
text-check:
	$(MAKE) line-width-check-test
	$(MAKE) line-width-check

.PHONY: affected-test

## affected-test: Fails if a change maps to other checks than the test table of scripts/affected.sh says
affected-test:
	@ALL_CHECKS='$(STATIC_CHECKS) $(TEST_SUITES) test-e2e' scripts/affected-test.sh

.PHONY: pr-title-check pr-title-check-test

# Pull requests are squash-merged, so a title becomes a commit subject on main.
# These are the only copies of the title rules; CI (pr-title.yml) runs the
# check.
PR_TITLE_TYPES := feat fix refactor test docs build ci dev
# Squash merging appends " (#N)"; 64 keeps the subject within 72 characters
# for pull request numbers up to four digits.
PR_TITLE_MAX := 64

## pr-title-check: Fails if PR_TITLE breaks the pull request title format 'type: summary'
## ---- Usage: PR_TITLE='feat: add decks' make pr-title-check
# The title is read from the environment only, never expanded by make or
# interpolated into the script, because it is untrusted text.
pr-title-check:
	@PR_TITLE_TYPES='$(PR_TITLE_TYPES)' PR_TITLE_MAX='$(PR_TITLE_MAX)' scripts/pr-title-check.sh

## pr-title-check-test: Fails if pr-title-check accepts or rejects a title in its test table unexpectedly
# MAKE_COMMAND rather than MAKE: make runs a line that names $(MAKE) even
# under make -n, so a dry run would run the test table.
pr-title-check-test:
	@MAKE='$(MAKE_COMMAND)' scripts/pr-title-check-test.sh

.PHONY: scripts-lint

## scripts-lint: Lints the shell scripts in scripts/ with ShellCheck and fails if a tracked *.sh isn't executable in git
# The mode check reads the index (git ls-files -s), not the checkout: a clone
# gets the mode git records, and devcontainer.json runs post-create.sh directly.
# ShellCheck is pinned in backend/tools/go.mod as a WebAssembly build, which
# opens only files under its working directory. go tool -n builds it and
# prints its path, so it runs from the repository root rather than backend/.
scripts-lint:
	@git ls-files -s -- '*.sh' | awk '$$1 != "100755" { mode = $$1; sub(/^[^\t]*\t/, ""); print "scripts-lint: " $$0 " is " mode " in git, needs 100755 (git update-index --chmod=+x " $$0 ")"; bad = 1 } END { exit bad }'
	shellcheck=$$($(GO_TOOL) -n shellcheck) && "$$shellcheck" scripts/*.sh

.PHONY: line-width-check line-width-check-test

## line-width-check: Fails if a Markdown line or a code comment runs past 80 columns
# Formatters lay out code, but none rewraps prose or comments. The rules are
# in frontend/tools/line-width-check.ts, which needs Node only: it has no
# dependencies, so it runs without make fe-deps.
line-width-check:
	@FRONTEND_TOOLS_DIR='$(FRONTEND_TOOLS_DIR)' scripts/line-width-check.sh

## line-width-check-test: Runs the line width check's tests
line-width-check-test:
	node --test $(FRONTEND_TOOLS_DIR)/line-width-check.test.ts
