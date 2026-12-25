#!/usr/bin/env bash
# Runs the gates it's given, in order, and stops at the first failure (make
# check). Their browser and Go tests use the whole machine, so with several
# clones' devcontainers on one machine, one clone runs them at a time and the
# others wait: the script holds a lock on CHECK_LOCK, a file on a volume the
# clones share, which also names the clone that holds it. Linux releases the
# lock when the script ends, however it ends. The gates don't inherit it, so a
# process one leaves behind can't keep it. Several waiting clones don't get it
# in any set order.
#
# Arguments: the gates, each a Make target.
# Environment: MAKE (the make that runs the gates), CHECK_LOCK (unset, as on
# CI, nothing waits) and LUDUS_NAME (the clone's name, for the lock); the
# devcontainer sets the last two.
set -euo pipefail

[ $# -gt 0 ] || { echo "usage: $0 <target>..." >&2; exit 2; }

if [ -n "${CHECK_LOCK-}" ]; then
	# Opened for reading and writing, which keeps the holder's name in it.
	exec 9<>"$CHECK_LOCK"
	if ! flock -n 9; then
		read -r holder <"$CHECK_LOCK" || true
		echo "==> Waiting for ${holder:-another clone}'s make check to finish..."
		SECONDS=0
		flock 9
		echo "==> Starting make check after waiting $SECONDS s"
	fi
	echo "${LUDUS_NAME-}" >"$CHECK_LOCK"
fi

for gate in "$@"; do
	"$MAKE" "$gate" 9>&-
done
