#!/usr/bin/env bash
# Fails if a backend test package has no main_test.go with its TestMain (make
# be-test-main-check). The TestMain checks for goroutines the tests left
# running, through leakcheck.Run or testkit.Run, so a package without one
# goes unchecked. Untracked files count. Every package missing one is
# reported before the script fails.
#
# Environment: BACKEND_DIR.
set -euo pipefail

cd "$BACKEND_DIR"
status=0
while IFS= read -r dir; do
	main=${dir:+$dir/}main_test.go
	if ! grep -q '^func TestMain(m \*testing\.M) {' "$main" 2>/dev/null; then
		echo "${dir:-.}: no TestMain in $main"
		status=1
	fi
done < <(
	git ls-files -z --cached --others --exclude-standard -- '*_test.go' |
		while IFS= read -r -d '' file; do
			[ -f "$file" ] || continue
			dirname=${file%/*}
			[ "$dirname" != "$file" ] || dirname=
			printf '%s\n' "$dirname"
		done | sort -u
)
exit "$status"
