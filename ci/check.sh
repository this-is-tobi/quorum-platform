#!/usr/bin/env bash
# CI's tests and linters over the code, in one command: `make check`, or `make check CHECKS="web-lint web-test"` for
# some of them by name. Each check is its make target. A line says how each one ended and how long it took, what the
# failed ones said follows, and the exit code is the worst of theirs. Left to CI: the image builds and the kind test,
# the scans, and the checks of commit messages, workflows and the chart's README and schema.
#
# A run writes into a directory of its own, .tools/check/<time>-<process>/, what each check says in <name>.log, so that
# it shares no file with a run beside it. The ten newest of the earlier runs' directories are kept.
#
# The checks run in three groups, one after the other, by what they share:
#
#   together   they write nothing in common: what several of them install or fetch is made once, before.
#   browsers   after the Go tests, since both fill the database's connections, and since the build writes
#              internal/web/dist/app, which Go code embeds while the tests compile.
#   alone      the timing tests: a busy machine makes a time lie.
#
# The test database (compose.test.yaml) is started once if a check needs it, and removed however the run ends.
# Bash 3.2, as macOS has, will do.
set -euo pipefail
cd "$(dirname "$0")/.."

together="fmt-check vet lint test web-lint web-test generate-check chart-test chart-lint exports-check"
browsers="e2e-web-parts compose-check"
alone="test-perf"
every="$together $browsers $alone"
runs=.tools/check

red='' green='' dim='' reset='' clear=''
if [ -t 1 ]; then
	clear=$'\r\033[K'
	if [ -z "${NO_COLOR:-}" ]; then red=$'\033[31m' green=$'\033[32m' dim=$'\033[2m' reset=$'\033[0m'; fi
fi

for name in "$@"; do
	case " $every " in
	*" $name "*) ;;
	*) echo "check: no check is named $name; the checks are: $every" >&2 && exit 2 ;;
	esac
done
selected=" ${*:-$every} "

# The end of a run, passing or not, looks with ps for what it started, and takes the database down after. Without ps it
# would end there: nothing is started.
command -v ps >/dev/null || { echo "check: ps is not found, which a run needs to stop what it started: install it (procps)" >&2; exit 1; }

# Given a database, the Go tests use that one, as `make test` does. Given none, they are all given the one this starts:
# `make test` removes a database it started itself, and exports-check and test-perf run it too.
own=''
if [ -z "${QUORUM_PLATFORM_TEST_DATABASE_URL:-}" ]; then
	own=1
	export QUORUM_PLATFORM_TEST_DATABASE_URL="${TEST_DB_URL:?is set by the Makefile: run make check}"
fi

# What several checks' targets would each run first is run once before any of them, so that each then finds it done:
# two installs, or two fetches, would write one folder at once.
needs() {
	case $1 in
	web-lint | web-test | generate-check) echo web-install ;;
	chart-test | chart-lint) echo chart-deps ;;
	e2e-web-parts) echo web-install test-db-up ;;
	test | exports-check | test-perf) [ -z "$own" ] || echo test-db-up ;;
	esac
}
needed=" "
for name in $every; do
	case $selected in *" $name "*) needed="$needed$(needs "$name" | tr '\n' ' ') " ;; esac
done

# The database is one for the machine, on one port: one that is already there is someone's, maybe in the middle of a
# run, and is neither used nor removed.
case $needed in
*" test-db-up "*)
	if [ -n "$(docker compose -f compose.test.yaml ps -q 2>/dev/null)" ]; then
		echo "check: the test database is already running: stop it with make test-db-down, once nothing uses it" >&2
		exit 1
	fi
	;;
esac

duration() {
	if [ "$1" -lt 60 ]; then echo "${1}s"; else printf '%dm%02ds\n' $(($1 / 60)) $(($1 % 60)); fi
}

# On a terminal, the names of what runs, on one line that is rewritten and cut at the screen's edge; a log has none.
show() {
	[ -z "$clear" ] || printf '%s\033[?7l%s%s%s\033[?7h' "$clear" "$dim" "$*" "$reset"
}

# Removes the directories of the earlier runs but the ten newest, as their names sort by time, and none of a run whose
# process still goes. Nothing else under .tools/check is touched.
prune() {
	local one i earlier=()
	for one in "$runs"/*; do
		if [[ ${one##*/} =~ ^[0-9]{8}-[0-9]{6}-[0-9]+$ ]] && [ -d "$one" ] && [ ! -L "$one" ]; then earlier+=("$one"); fi
	done
	for ((i = 0; i < ${#earlier[@]} - 10; i++)); do
		kill -0 "${earlier[i]##*-}" 2>/dev/null || rm -rf -- "${earlier[i]}" || true
	done
}

# A check's make has children of its own, and they have theirs: test binaries, browsers, servers in process groups of
# their own. So every process under this script is asked to stop, given a minute for what it does as it stops
# (compose-check removes its containers), and killed if it is still there. One kind is not asked: a removal of Docker's
# (`down`), which cut short leaves containers behind. Its other commands are, so that what waits on one can clean up.
# shellcheck disable=SC2329 # run by cleanup, which the trap runs
stop() {
	local all pid alive tries=0
	all=$(ps -A -o pid= -o ppid= | awk -v top=$$ '
		{ under[$2] = under[$2] " " $1 }
		END { walk(top) }
		function walk(parent,   n, i, child) { n = split(under[parent], child, " "); for (i = 1; i <= n; i++) { print child[i]; walk(child[i]) } }')
	for pid in $all; do
		# The command's name, which macOS gives with its path, then its arguments.
		case $(ps -o comm= -p "$pid" || true) in
		docker | */docker | docker-compose | */docker-compose)
			case " $(ps -o args= -p "$pid" || true) " in *" down "*) continue ;; esac
			;;
		esac
		kill "$pid" 2>/dev/null || true
	done
	# Said once everything is asked, so that nothing said can come in the way of it.
	[ -z "$running" ] || echo "${clear}check: interrupted; stopping what it started (logs: $logs)" >&2 || true
	while [ "$tries" -lt 600 ]; do
		alive=''
		for pid in $all; do ! kill -0 "$pid" 2>/dev/null || alive=1; done
		[ -n "$alive" ] || return 0
		sleep 0.1
		tries=$((tries + 1))
	done
	# shellcheck disable=SC2086
	kill -9 $all 2>/dev/null || true
}

running='' database='' broken=' ' failed='' finished='' logs='' count=0 failures=0 worst=0 began=$SECONDS

# shellcheck disable=SC2329 # run by the trap
cleanup() {
	# Before anything else, so that nothing ends this half way: neither a second signal, nor a write to the pipe that
	# `| tee` leaves closed once a Ctrl-C has ended tee.
	trap '' HUP INT QUIT TERM PIPE
	# bash 3.2 keeps what a failed write left and adds it to the next command substitution, where stop() reads the names
	# of processes: this writes it away.
	echo >/dev/null
	# Whatever `running` says: a signal can land between the start of a check and the line that records it.
	stop
	if [ -n "$database" ]; then
		# A run whose directory has gone still removes its database: its log needs a place.
		mkdir -p "$logs" || true
		make --no-print-directory test-db-down >"$logs/test-db-down.log" 2>&1 ||
			echo "check: the test database was not removed ($logs/test-db-down.log): run make test-db-down" >&2 || true
	fi
	# bash 3.2 ends with 0 a script that `set -u` stops when it has an EXIT trap: a run that did not reach its end never
	# passes.
	[ -n "$finished" ] || [ "$1" -ne 0 ] || exit 1
}
trap 'cleanup $?' EXIT
trap 'exit 130' HUP INT QUIT TERM

mkdir -p "$runs"
prune
logs=$runs/$(date +%Y%m%d-%H%M%S)-$$
mkdir "$logs"

for target in web-install chart-deps test-db-up; do
	case $needed in *" $target "*) ;; *) continue ;; esac
	[ "$target" != test-db-up ] || database=1
	show "$target"
	make --no-print-directory "$target" >"$logs/$target.log" 2>&1 || broken="$broken$target "
done

# One check, in a process of its own, which ends with the check's exit code; what it says goes to its log. It fails with
# what its preparation said, and is not run, when that failed.
check() {
	# Red until the log is open: bash 3.2 goes on past the failed redirection of a group of commands, `set -e` or not.
	local target status=1
	# The script is what stops a check. One that a Ctrl-C or a Ctrl-\ ended by itself, as bash 5.2 lets a Ctrl-C on Linux,
	# would leave what it had started in a group of its own with no parent to be found by.
	trap '' INT QUIT
	{
		status=0
		for target in $(needs "$1"); do
			case $broken in *" $target "*)
				echo "make $target failed:"
				cat "$logs/$target.log"
				status=1
				;;
			esac
		done
		if [ "$status" -eq 0 ]; then
			case $1 in
			# The whole machine is this run's, where `make test` alone leaves room for other work.
			test) make --no-print-directory test TEST_PACKAGES="${TEST_PACKAGES:-4}" || status=$? ;;
			# Vitest accepts a leftover `.only` unless CI is set, and CI refuses it. `make web-test` by hand accepts one.
			web-test) CI=true make --no-print-directory web-test || status=$? ;;
			*) make --no-print-directory "$1" || status=$? ;;
			esac
		fi
	} >"$logs/$1.log" 2>&1 </dev/null
	return "$status"
}

# A check's line, from its name, its exit code and its seconds.
report() {
	local mark="${green}✓${reset}" note=''
	count=$((count + 1))
	if [ "$2" -ne 0 ]; then
		mark="${red}✗${reset}" failed="$failed $1" failures=$((failures + 1))
		[ "$2" -le "$worst" ] || worst=$2
		# golangci-lint runs once at a time on a machine. Its lock is left as it is, and the line says why lint failed.
		if grep -q 'parallel golangci-lint is running' "$logs/$1.log"; then
			note='  another golangci-lint runs on this machine: run again once it ends'
		fi
	fi
	printf '%s%s %-14s %6s%s\n' "$clear" "$mark" "$1" "$(duration "$3")" "$note"
}

show_running() {
	local one names=''
	for one in $running; do names="$names ${one%%:*}"; done
	show "${names# }"
}

# Starts the selected checks of a group side by side, and says how each ended, as it ends.
group() {
	local name one pid status
	for name in $1; do
		case $selected in *" $name "*) ;; *) continue ;; esac
		check "$name" &
		running="$running $name:$!:$SECONDS"
	done
	show_running
	while [ -n "$running" ]; do
		sleep 0.2
		for one in $running; do
			name=${one%%:*} pid=${one#*:}
			pid=${pid%:*}
			! kill -0 "$pid" 2>/dev/null || continue
			# A check's status is its own job's, that of one killed from outside included.
			status=0
			wait "$pid" || status=$?
			report "$name" "$status" $((SECONDS - ${one##*:}))
			running=${running/ $one/}
			show_running
		done
	done
}

group "$together"
group "$browsers"
group "$alone"

for name in $failed; do
	printf '\n%s── %s%s  %s/%s.log\n' "$red" "$name" "$reset" "$logs" "$name"
	cat "$logs/$name.log" || true
done
took=$(duration $((SECONDS - began))) noun=checks
[ "$count" -ne 1 ] || noun=check
if [ -z "$failed" ]; then
	printf '\n%s %s passed in %s\n' "$count" "$noun" "$took"
else
	printf '\n%s of %s %s failed in %s:%s\n' "$failures" "$count" "$noun" "$took" "$failed"
fi
printf 'logs: %s\n' "$logs"
finished=1
exit "$worst"
