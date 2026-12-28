#!/usr/bin/env bash
# Runs the gates it's given, in order, and stops at the first failure (make
# check, check-static, check-commit and check-branch). The test suites use the
# whole machine, so with several clones' devcontainers on one machine, one
# clone runs them at a time and the others wait: when a gate is a test suite,
# the script holds a lock on CHECK_LOCK, a file on a volume the clones share,
# which also names the clone that holds it. Linux releases the lock when the
# script ends, however it ends. The gates don't inherit it, so a process one
# leaves behind can't keep it. Several waiting clones don't get it in any set
# order.
#
# Arguments: the gates, each a Make target.
# Environment: MAKE (the make that runs the gates), CHECK_LOCK (unset, as on
# CI, nothing waits) and LUDUS_NAME (the clone's name, for the lock); the
# devcontainer sets the last two.
set -euo pipefail

[ $# -gt 0 ] || { echo "usage: $0 <target>..." >&2; exit 2; }

suites=
for gate in "$@"; do
	case $gate in
		*-test-* | test-e2e) suites=1 ;;
	esac
done

if [ -n "$suites" ] && [ -n "${CHECK_LOCK-}" ]; then
	# Opened for reading and writing, which keeps the holder's name in it.
	exec 9<>"$CHECK_LOCK"
	# Each second without the lock, a look at who holds it: with several
	# clones waiting, another one can get it first.
	waiting_for=
	SECONDS=0
	until flock -w 1 9; do
		read -r holder <"$CHECK_LOCK" || true
		holder=${holder:-another clone}
		if [ "$holder" != "$waiting_for" ]; then
			echo "==> Waiting for $holder's checks to finish..."
			waiting_for=$holder
		fi
	done
	if [ -n "$waiting_for" ]; then
		echo "==> Starting the checks after waiting $SECONDS s"
	fi
	echo "${LUDUS_NAME-}" >"$CHECK_LOCK"
fi

for gate in "$@"; do
	"$MAKE" "$gate" 9>&-
done
