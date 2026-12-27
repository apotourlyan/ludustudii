#!/usr/bin/env bash
# Fails unless every job of ci.yml did what the change needs (make ci-gate):
# the affected job, which lists the needed ones, passed, each needed job
# passed, and each other job was skipped (ADR 0071). GitHub takes a skipped
# job for a passed one, so one skipped for any other reason, such as a failed
# affected job, has to fail here. Reports every job before the script fails.
#
# Environment: CI_NEEDS, the needs context of the job that runs this, as JSON:
# {"<job>": {"result": "success", "outputs": {…}}, …}, with affected's
# outputs.jobs a JSON array of job IDs, as ci-jobs.sh prints it.
set -euo pipefail

# One line per job: ok or bad, then what it did and what was wanted. A needed
# job that the gate doesn't wait for is missing from the context.
report=$(jq -r '
	. as $needs
	| ($needs.affected.outputs.jobs // "[]" | fromjson) as $jobs
	| (["affected"] + $jobs + ($needs | keys) | unique)[]
	| . as $job
	| (if $job == "affected" or ($jobs | index([$job])) then "success" else "skipped" end) as $want
	| ($needs[$job].result // "missing") as $got
	| "\(if $got == $want then "ok" else "bad" end) \($job): \($got), want \($want)"
' <<<"${CI_NEEDS:?}")

echo "$report"
[ -n "$report" ] && ! grep -q '^bad ' <<<"$report"
