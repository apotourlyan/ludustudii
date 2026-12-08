#!/usr/bin/env bash
# Fails if a backend test package has no main_test.go whose TestMain checks
# for goroutines the tests left running (make be-test-main-check). The
# TestMain's body must be exactly os.Exit(testkit.Run(m)) or
# os.Exit(leakcheck.Run(m)), or os.Exit(Run(m)) in testkit and leakcheck,
# which define Run themselves. Anything else, such as os.Exit(m.Run()), runs
# the tests without the check. Untracked files count. Every package that
# fails is reported before the script fails.
#
# Environment: BACKEND_DIR.
set -euo pipefail

# testmain_body <file>: prints the body of the file's TestMain, trimmed, or
# nothing when the file has none. The body ends at the first line that is
# only "}", or on the func line itself in the one-line form.
testmain_body() {
	awk '
		/^func TestMain\(m \*testing\.M\) \{/ {
			inside = 1
			body = $0
			sub(/^func TestMain\(m \*testing\.M\) \{/, "", body)
			if (body ~ /\}[[:space:]]*$/) {
				sub(/\}[[:space:]]*$/, "", body)
				found = 1
				exit
			}
			next
		}
		inside && /^\}$/ { found = 1; exit }
		inside {
			line = $0
			sub(/^[[:space:]]+/, "", line)
			body = body "\n" line
		}
		END {
			if (found) {
				gsub(/^[[:space:]]+|[[:space:]]+$/, "", body)
				print body
			}
		}
	' "$1"
}

cd "$BACKEND_DIR"
status=0
while IFS= read -r dir; do
	main=${dir:+$dir/}main_test.go
	if [ ! -f "$main" ]; then
		echo "${dir:-.}: no $main"
		status=1
		continue
	fi
	body=$(testmain_body "$main")
	case $body in
		'os.Exit(testkit.Run(m))' | 'os.Exit(leakcheck.Run(m))') continue ;;
		'os.Exit(Run(m))')
			case $dir in
				internal/testkit | internal/testkit/leakcheck) continue ;;
			esac
			;;
	esac
	if [ -z "$body" ]; then
		echo "$main: no TestMain"
	else
		echo "$main: TestMain runs '${body//$'\n'/; }', want" \
			"os.Exit(testkit.Run(m)) or os.Exit(leakcheck.Run(m))"
	fi
	status=1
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
