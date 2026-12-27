#!/usr/bin/env bash
# Fails if ci-jobs.sh or ci-gate.sh answers a case below unexpectedly (make
# ci-jobs-test), if ci.yml's jobs aren't the ones they know, or if its make
# check job doesn't always run: a job it doesn't wait for could fail unnoticed,
# and GitHub takes a skipped make check for a passed one.
set -euo pipefail

status=0

# expect <case> <got> <want>
expect() {
	[ "$2" = "$3" ] || { printf 'ci-jobs-test: %s: got "%s", want "%s"\n' "$@"; status=1; }
}

# The jobs, without and with a base. affected-test covers the mapping.
all='["static","fe-test-unit","fe-test-integration","be-test","test-e2e"]'
got=$(env -u GITHUB_OUTPUT CI_BASE= scripts/ci-jobs.sh)
expect 'every job' "$got" "jobs=$all
static=repo-check text-check fe-static-check be-static-check"
got=$(env -u GITHUB_OUTPUT CI_BASE=no-such-base scripts/ci-jobs.sh 2>/dev/null) && got="passed: $got"
expect 'an unknown base' "$got" ''

# gate <jobs, a JSON array> <job=result>...: pass or fail.
gate() {
	local needs
	needs=$(jq -n --arg jobs "$1" '
		[$ARGS.positional[] | split("=") | {key: .[0], value: {result: .[1], outputs: {}}}]
		| from_entries
		| if $jobs == "" then . else .affected.outputs.jobs = $jobs end' --args "${@:2}")
	if CI_NEEDS=$needs scripts/ci-gate.sh >/dev/null 2>&1; then echo pass; else echo fail; fi
}

ok=(affected=success static=success)
expect 'everything passed' "$(gate '["static","be-test"]' "${ok[@]}" be-test=success)" pass
expect 'an unneeded job skipped' "$(gate '["static"]' "${ok[@]}" be-test=skipped)" pass
expect 'a needed job failed' "$(gate '["static","be-test"]' "${ok[@]}" be-test=failure)" fail
expect 'a needed job cancelled' "$(gate '["static","be-test"]' "${ok[@]}" be-test=cancelled)" fail
expect 'a needed job skipped' "$(gate '["static","be-test"]' "${ok[@]}" be-test=skipped)" fail
expect 'a needed job missing' "$(gate '["static","be-test"]' "${ok[@]}")" fail
expect 'an unneeded job failed' "$(gate '["static"]' "${ok[@]}" be-test=failure)" fail
expect 'the mapping failed' "$(gate '' affected=failure static=skipped be-test=skipped)" fail
expect 'the mapping cancelled' "$(gate '' affected=cancelled static=skipped be-test=skipped)" fail
expect 'the mapping passed without jobs' "$(gate '' affected=success static=success)" fail
expect 'the mapping passed without jobs, all skipped' "$(gate '' affected=success static=skipped be-test=skipped)" fail
expect 'the mapping passed with an empty list' "$(gate '[]' affected=success static=skipped be-test=skipped)" fail
expect 'no jobs at all' "$(gate '')" fail

# ci.yml's job IDs, and what its check job waits for.
ci=.github/workflows/ci.yml
jobs=$(awk '/^jobs:/ { on = 1; next } on && /^  [a-z][a-z0-9-]*:$/ { gsub(/[ :]/, ""); print }' "$ci" | sort | paste -sd' ')
want=$(jq -r '. + ["affected", "check"] | .[]' <<<"$all" | sort | paste -sd' ')
expect "$ci's jobs" "$jobs" "$want"
needs=$(awk '/^  check:$/ { on = 1; next } on && /^  [a-z]/ { on = 0 } on && sub(/^      - /, "") && !/:/ { print }' "$ci" | sort | paste -sd' ')
want=$(jq -r '. + ["affected"] | .[]' <<<"$all" | sort | paste -sd' ')
expect "what $ci's check job waits for" "$needs" "$want"
condition=$(awk '/^  check:$/ { on = 1; next } on && /^  [a-z]/ { on = 0 } on && sub(/^    if: /, "") { print }' "$ci")
expect "when $ci's check job runs" "$condition" 'always()'

exit "$status"
