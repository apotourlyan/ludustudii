#!/usr/bin/env bash
# Prints the jobs of ci.yml that a change needs (make ci-jobs), from the checks
# affected.sh maps its files to (ADR 0071), as two GitHub step outputs:
#   jobs    a JSON array of job IDs
#   static  the static checks the static job runs, Make targets separated by
#           spaces
# A job is named for the Make target it runs, except static, which runs every
# *-check, and be-test, which runs both of the backend's suites. It prints
# nothing when the mapping fails.
#
# Environment: CI_BASE (what the change is compared with; empty means that
# every job is needed, as on main) and GITHUB_OUTPUT (optional; stdout
# without it).
set -euo pipefail

if [ -n "${CI_BASE-}" ]; then
	checks=$(scripts/affected.sh branch "$CI_BASE")
else
	checks=$(scripts/affected.sh all)
fi

static=()
jobs=()
for check in $checks; do
	case $check in
		*-check)
			static+=("$check")
			job=static
			;;
		be-test-*) job=be-test ;;
		*) job=$check ;;
	esac
	[[ " ${jobs[*]} " == *" $job "* ]] || jobs+=("$job")
done

# Assigned before it's printed: a failure inside echo wouldn't end the script.
json=$(jq -cn '$ARGS.positional' --args "${jobs[@]}")
{
	echo "jobs=$json"
	echo "static=${static[*]}"
} >>"${GITHUB_OUTPUT:-/dev/stdout}"
