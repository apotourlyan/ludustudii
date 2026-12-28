#!/usr/bin/env bash
# Fails if affected.sh maps a change to other checks than its test table says
# (make affected-test). Each case is a commit in a repository of its own, made
# for the run in a temporary folder, so the cases cover what git reports as
# well as the mapping. It also fails when a change that needs every check
# doesn't get all that make check runs and the end-to-end tests, so a new
# check can't be left out.
#
# Environment: ALL_CHECKS, the targets make check runs, and test-e2e.
set -euo pipefail

affected=$PWD/scripts/affected.sh
status=0

# Git's variables, set when a rebase runs this, and the user's settings would
# point the cases at another repository or change what they do.
mapfile -t git_vars < <(git rev-parse --local-env-vars)
unset "${git_vars[@]}"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=Test GIT_AUTHOR_EMAIL=user@example.com
export GIT_COMMITTER_NAME=Test GIT_COMMITTER_EMAIL=user@example.com

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cd "$dir"

# fail <case> <got> <want>
fail() {
	printf 'affected-test: %s: got "%s", want "%s"\n' "$1" "$2" "$3"
	status=1
}

# expect <case> <want> <argument>...: what affected.sh prints, on one line.
expect() {
	local name=$1 want=$2 got
	shift 2
	got=$("$affected" "$@" 2>/dev/null | paste -sd' ') || got=failed
	[ "$got" = "$want" ] || fail "$name ($1)" "$got" "$want"
}

# The checks of each kind of change, for a branch and for a commit.
declare -A branch=(
	[text]='text-check'
	[fe]='text-check fe-static-check fe-test-unit fe-test-integration test-e2e'
	[be]='text-check be-static-check be-test-unit be-test-integration test-e2e'
	[both]='text-check fe-static-check be-static-check fe-test-unit fe-test-integration be-test-unit be-test-integration test-e2e'
	[all]='repo-check text-check fe-static-check be-static-check fe-test-unit fe-test-integration be-test-unit be-test-integration test-e2e'
)
declare -A commit=(
	[text]='text-check'
	[fe]='text-check fe-static-check fe-test-unit'
	[be]='text-check be-static-check be-test-unit'
	[both]='text-check fe-static-check be-static-check fe-test-unit be-test-unit'
	[all]='repo-check text-check fe-static-check be-static-check fe-test-unit be-test-unit'
)

# expect_kind <case> <kind>: the last commit's checks, both ways.
expect_kind() {
	expect "$1" "${branch[$2]}" branch HEAD^
	expect "$1" "${commit[$2]}" commit
}

# write <path>...: creates or changes files.
write() {
	local path
	for path in "$@"; do
		mkdir -p "$(dirname "./$path")"
		echo "$RANDOM$RANDOM" >>"$path"
	done
}

save() {
	git add -A
	git commit -q --allow-empty -m "$1"
}

git init -q -b main
write frontend/src/moved.ts backend/internal/deleted.go
save start

# 'kind|files', the files separated by spaces.
cases=(
	'text|README.md'
	'text|docs/adr/0001-a.md .claude/skills/a/SKILL.md'
	'text|backend/migrations/goose.md frontend/README.md'
	'fe|frontend/src/a.ts'
	'fe|frontend/src/a.ts README.md'
	'fe|frontend/tests/e2e/a.spec.ts'
	'be|backend/internal/a.go'
	'be|backend/go.mod'
	'be|backend/migrations/00001_a.sql'
	'both|frontend/src/a.ts backend/internal/a.go'
	'all|backend/apispec/paths/a.yml'
	'all|backend/internal/infra/apidocs/dist/openapi.json'
	'all|backend/tools/go.mod'
	'all|frontend/package.json'
	'all|frontend/package-lock.json'
	'all|frontend/tools/package-lock.json'
	'all|frontend/tools/junit-summary.ts'
	'all|frontend/a.sh'
	'all|scripts/a.sh'
	'all|Makefile'
	'all|make/fe.mk'
	'all|.github/workflows/ci.yml'
	'all|.devcontainer/docker-compose.yml'
	'all|.gitignore'
	'all|unknown/a.txt README.md'
	'all|frontendish/a.ts'
)
for case in "${cases[@]}"; do
	read -ra files <<<"${case#*|}"
	write "${files[@]}"
	save "$case"
	expect_kind "${case#*|}" "${case%%|*}"
done

save empty
expect_kind 'no files' text

write $'docs/a\tb.md'
save quoted
expect_kind 'a name git quotes' all

git rm -q backend/internal/deleted.go
save delete
expect_kind 'a deleted file' be

mkdir -p backend/internal
git mv frontend/src/moved.ts backend/internal/moved.go
save rename
expect_kind 'a file renamed across the halves' both

# A branch counts its own files, not those main got meanwhile, before and
# after it merges main; a merge commit counts what it brings in.
git switch -q -c topic
write frontend/src/topic.ts
save topic
git switch -q main
write backend/internal/main.go
save main
git switch -q topic
expect 'a branch behind main' "${branch[fe]}" branch main
git merge -q -m merge main
expect 'a branch that merged main' "${branch[fe]}" branch main
expect 'a merge of main' "${commit[be]}" commit

# Uncommitted files are part of a branch, and not of its last commit.
git switch -q -c uncommitted main
write backend/internal/main.go
expect 'an uncommitted change' "${branch[be]}" branch main
git reset -q --hard
write frontend/src/untracked.ts
expect 'an untracked file' "${branch[fe]}" branch main
expect 'an untracked file' "${commit[be]}" commit
rm frontend/src/untracked.ts

# What can't be read fails.
expect 'an unknown base' failed branch nowhere
git switch -q --orphan orphan
save orphan
expect 'a base with no common commit' failed branch main
expect 'a commit without a parent' failed commit
expect 'no base' failed branch
expect 'an unknown scope' failed everything

expect 'every check' "${branch[all]}" all
# The table's "all" is every check there is.
[ "${branch[all]}" = "$ALL_CHECKS" ] ||
	fail 'make check and test-e2e' "$ALL_CHECKS" "${branch[all]}"

exit "$status"
