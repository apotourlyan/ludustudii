#!/usr/bin/env bash
# Prints the checks a change needs, each a Make target, one per line, in the
# order to run them (ADR 0071). The change is the files that differ from a
# base, deleted ones and both names of a renamed one included. Every file
# maps to checks in add_checks; a path it doesn't know needs all of them. A
# base that can't be read fails the script: it never prints too few.
#
# Arguments, one of:
#   commit         the static checks and unit tests for the files of the last
#                  commit, against its first parent
#   branch <base>  every check for the files of the branch since it left
#                  <base>, uncommitted and untracked ones included
#   all            every check
set -euo pipefail

usage() {
	echo "usage: $0 commit | branch <base> | all" >&2
	exit 2
}

# Which parts of the repository the change affects. The text checks read
# every file, so they always run.
frontend=
backend=
repo=

# add_checks <path>: marks what a changed file affects. The first pattern that
# matches decides, so the files both halves read come before the halves.
add_checks() {
	case $1 in
		*.md) ;;
		# Read by both halves or by the repository's own checks: the API spec
		# and its bundle, the versions of Scalar, which the backend embeds, and
		# of Node, the pins of the tools, ShellCheck among them, and the client
		# app's tools, which render every suite's test summary on CI.
		backend/apispec/* | backend/internal/infra/apidocs/dist/* | backend/tools/* | \
			frontend/package.json | frontend/package-lock.json | frontend/tools/* | *.sh)
			frontend=1 backend=1 repo=1
			;;
		frontend/*) frontend=1 ;;
		backend/*) backend=1 ;;
		# The make files, scripts, CI, the devcontainer and any path without a
		# rule. Git quotes a name with special characters, so it ends up here
		# too.
		*) frontend=1 backend=1 repo=1 ;;
	esac
}

scope=${1-}
files=
case $scope:$# in
	commit:1)
		files=$(git diff --name-only --no-renames HEAD^ HEAD)
		;;
	branch:2)
		base=$(git merge-base "$2" HEAD) ||
			{ echo "affected: no common commit with '$2'; fetch it, or give another base" >&2; exit 1; }
		files=$(git diff --name-only --no-renames "$base")
		untracked=$(git ls-files --others --exclude-standard)
		files+=$'\n'$untracked
		;;
	all:1)
		frontend=1 backend=1 repo=1
		;;
	*) usage ;;
esac

while IFS= read -r file; do
	[ -z "$file" ] || add_checks "$file"
done <<<"$files"

# The static checks, fast to slow, then the tests. A commit runs only the
# unit tests.
[ -z "$repo" ] || echo repo-check
echo text-check
[ -z "$frontend" ] || echo fe-static-check
[ -z "$backend" ] || echo be-static-check
[ -z "$frontend" ] || echo fe-test-unit
[ -z "$frontend" ] || [ "$scope" = commit ] || echo fe-test-integration
[ -z "$backend" ] || echo be-test-unit
[ -z "$backend" ] || [ "$scope" = commit ] || echo be-test-integration
[ -z "$frontend$backend" ] || [ "$scope" = commit ] || echo test-e2e
