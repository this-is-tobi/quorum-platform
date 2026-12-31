#!/usr/bin/env bash
# Runs one part of a browser's tests, from web/:
#
#   bash e2e/part.sh <browser>-<part>-of-<total> [Playwright's options]
#
# The browser's tests are dealt out in turn as units: part 2 of 10 takes the 2nd, the 12th, the 22nd. A unit is a whole
# file, since a serial describe runs in one piece and the tests of a file share set-ups that a part would pay again. The
# accessibility file (a11y.spec.ts), most of Chromium's time, has no such tie among the tests of its shared server, so
# each of them is a unit of its own; its other tests are one. The files are dealt first, in the order Playwright lists
# them, a file counted where its first test stands, and the shared server's tests after them: on the times of CI's runs
# the parts come out more even that way than with each test dealt where it stands among the files.
#
# Bash 3.2, as macOS has, will do.
set -euo pipefail

usage="usage: bash e2e/part.sh <browser>-<part>-of-<total> [Playwright's options]"
[[ ${1:-} =~ ^([a-z]+)-([1-9][0-9]*)-of-([1-9][0-9]*)$ ]] || { echo "$usage" >&2; exit 2; }
name=$1 browser=${BASH_REMATCH[1]} part=${BASH_REMATCH[2]} total=${BASH_REMATCH[3]}
[ "$part" -le "$total" ] || { echo "$usage (there is no part $part of $total)" >&2; exit 2; }
shift

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Playwright's listing of the browser's tests, or of those a list file names, into $work/listed.
listed() {
	bunx playwright test --project="$browser" "$@" --list >"$work/listed" || { cat "$work/listed" >&2; exit 1; }
}

# A listed line is "  [chromium] › file:line:column › describe › title". A whole file's line in the list names the file
# alone. The browser's zero-reports project, whose lines are not the browser's, is its teardown and runs whatever a list
# holds.
listed
awk -v prefix="  [$browser] › " -v part="$part" -v total="$total" -v counted="$work/wanted" '
	index($0, prefix) != 1 { next }
	{ file = substr($0, length(prefix) + 1); sub(/:.*/, "", file) }
	file == "a11y.spec.ts" && index($0, " › the views of the shared server › ") { alone[++singles] = $0; next }
	{
		if (!(file in tests)) files[++whole] = file
		tests[file]++
		if (file == "a11y.spec.ts") lines[file] = lines[file] $0 "\n"
		else lines[file] = prefix file "\n"
	}
	END {
		for (unit = part; unit <= whole + singles; unit += total) {
			if (unit <= whole) {
				printf "%s", lines[files[unit]]
				wanted += tests[files[unit]]
			} else {
				print alone[unit - whole]
				wanted++
			}
		}
		print wanted + 0 >counted
	}
' "$work/listed" >"$work/part"

wanted=$(cat "$work/wanted")
[ "$wanted" -gt 0 ] || { echo "no test for $name" >&2; exit 1; }

# A line that names no test says nothing and runs nothing, and Playwright splits a line on ›, so that a title which holds
# one is such a line. The list is read back before it is run.
listed --test-list="$work/part"
found=$(grep -c "^  \[$browser\] › " "$work/listed" || true)
if [ "$found" -ne "$wanted" ]; then
	echo "the list of $name names $wanted tests and Playwright finds $found: a test whose title holds › cannot be listed" >&2
	exit 1
fi

# A leftover `.only` would run its test alone of all the part holds, and pass: refused here as it is in CI.
bunx playwright test --project="$browser" --test-list="$work/part" --forbid-only "$@"
