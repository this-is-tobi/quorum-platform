#!/bin/sh
# Builds the Compose stack, starts it, signs the local admin in, submits a result from a terminal as that person does,
# and stops it, as `make compose-check` and CI's test-compose job do, so that the one-machine path is tried on a Linux
# runner for every change to the code.
#
# It runs under a Compose project name of its own, quorum-platform-check, so that it never touches a person's
# own project or its volume, and its trap removes that project's containers, network and volume on every exit.
# compose/secrets is never removed: it is what a person's own stack reads too.
#
# The app's port is the host's 8080, which compose.yaml publishes: something that already answers there is
# refused, never stopped, since it is not this script's. The wait is on GET /v1/config, which only the app's
# port serves: /readyz is on the internal listener, which Compose does not publish, and any other path of the
# app's port answers the web app's page with a 200.
#
# The one-time code is read from the platform's console and goes to the sign-in request through a pipe: it is
# on no command line, and this script prints it nowhere (the logs it prints on a failure hold the console's
# line, as `docker compose logs` does).
#
# The terminal's submission is the one a person makes on one machine: bin/compose-check/quorum-runner, which
# `make compose-check` builds first, runs at a pseudo-terminal with no CI token and with CI out of its environment (GitHub's runners set
# it, and the runner never waits for a person where it is set). It shows a code, which this script reads from the
# terminal's output file and sends in the body of the request that allows it, as the project's page does. The
# code is on no command line and is printed nowhere: what the terminal showed is printed on a failure with its code
# masked.
set -eu

project=quorum-platform-check
base=http://localhost:8080
wait_seconds=300
# The project the terminal submits to, and the seconds the runner is given to show its code and to finish.
slug=check
terminal_seconds=120

cd "$(dirname "$0")/../.."

compose() {
  docker compose -p "$project" "$@"
}

if curl -s -o /dev/null --max-time 3 "$base/v1/config"; then
  echo "compose-check: something already answers on localhost:8080: stop it first (make compose-down)." >&2
  exit 1
fi

work=$(mktemp -d)
# The terminal's process, once it is started: the one this script started, which its end stops if it still runs.
terminal_pid=
cleanup() {
  # An interrupted run is told to stop more than once, by the terminal's Ctrl-C and then by `make check`, which stops
  # what it started: no later signal ends this half way.
  trap '' HUP INT TERM
  if [ -n "$terminal_pid" ]; then
    kill "$terminal_pid" 2>/dev/null || true
  fi
  # Docker answers a Ctrl-C all the same, and a `down` it stops leaves a volume the next run fails on: it is run once
  # more, the signal being spent by then.
  compose down --volumes --remove-orphans || compose down --volumes --remove-orphans || true
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

fail() {
  echo "compose-check: $1 failed; the logs follow." >&2
  compose logs --no-color >&2 || true
  exit 1
}

consoles_code() {
  compose logs --no-color platform 2>/dev/null | sed -n 's/.*sign in at .* with the code \([0-9A-Z-]*\) (valid.*/\1/p' | tail -n 1
}

config_says_local() {
  curl -fs --max-time 3 "$base/v1/config" | grep -q '"mode":"local"'
}

sign_in() {
  status=$(printf '{"code":"%s"}' "$1" | curl -s -o /dev/null -w '%{http_code}' --max-time 10 -c "$work/jar" \
    -H 'Content-Type: application/json' -H 'X-Quorum-Platform: 1' --data-binary @- "$base/auth/local")
  [ "$status" = 204 ]
}

reads_the_local_admin() {
  me=$(curl -fs --max-time 10 -b "$work/jar" "$base/v1/me")
  printf '%s' "$me" | grep -q '"role":"admin"' && printf '%s' "$me" | grep -q '"mode":"local"'
}

reads_the_policy() {
  curl -fs --max-time 10 -D - -o /dev/null "$base/" | grep -i '^content-security-policy:' | grep -q "require-trusted-types-for 'script'"
}

# The local admin's requests: the session's cookie and the header that every write of the platform asks for.
as_the_admin() {
  curl -s --max-time 10 -b "$work/jar" -H 'Content-Type: application/json' -H 'X-Quorum-Platform: 1' "$@"
}

adds_the_project() {
  status=$(printf '{"repository":"https://code.example.com/example/%s","name":"%s","slug":"%s","defaultBranch":"main"}' "$slug" "$slug" "$slug" \
    | as_the_admin -o /dev/null -w '%{http_code}' --data-binary @- "$base/v1/projects")
  [ "$status" = 201 ]
}

# One word to a shell: what `script` on Linux is given as its command, since it runs a string.
quoted() {
  printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"
}

# Runs the command at a pseudo-terminal, as a person's shell does, with the null device for its input (BSD's `script`
# refuses a socket or a pipe there). The syntax is BSD's on macOS and util-linux's on Linux. Neither CI, a CI token
# nor the step's summary file is in its environment, so that it is a person's sign-in that the runner asks for, and a
# person's run, which writes no line to a job's summary. It replaces the shell that calls it, which the caller starts
# in the background: the process it keeps is `script`, which a stop reaches.
at_a_terminal() {
  if [ "$(uname -s)" = Darwin ]; then
    exec env -u CI -u ACTIONS_ID_TOKEN_REQUEST_URL -u ACTIONS_ID_TOKEN_REQUEST_TOKEN -u GITHUB_STEP_SUMMARY script -q /dev/null "$@" </dev/null
  else
    line=
    for word in "$@"; do
      line="$line $(quoted "$word")"
    done
    exec env -u CI -u ACTIONS_ID_TOKEN_REQUEST_URL -u ACTIONS_ID_TOKEN_REQUEST_TOKEN -u GITHUB_STEP_SUMMARY script -qefc "${line# }" /dev/null </dev/null
  fi
}

# What the terminal showed, with every code it holds masked: the codes are of no use after the sign-in, and still printed nowhere.
shows_the_terminal() {
  sed 's/[BCDFGHJKLMNPQRSTVWXZ]\{4\}-[BCDFGHJKLMNPQRSTVWXZ]\{4\}/XXXX-XXXX/g' "$work/terminal" >&2 || true
}

# The code the terminal shows is two groups of four of the platform's twenty consonants.
terminals_code() {
  sed -n 's/.*enter \([BCDFGHJKLMNPQRSTVWXZ]\{4\}-[BCDFGHJKLMNPQRSTVWXZ]\{4\}\).*/\1/p' "$work/terminal" | head -n 1
}

allows_the_code() {
  status=$(printf '{"decision":"allow","userCode":"%s"}' "$1" \
    | as_the_admin -o /dev/null -w '%{http_code}' --data-binary @- "$base/v1/projects/$slug/device-sign-ins")
  [ "$status" = 200 ]
}

# The run is the person's: an upload, by the local admin, which the platform reads back.
reads_the_run() {
  run=$(as_the_admin -f "$base/v1/projects/$slug/runs/1")
  printf '%s' "$run" | grep -q '"provenance":"upload"' && printf '%s' "$run" | grep -q '"uploadedBy":"[^"]'
}

# Submits the one result of the tests as a person at a terminal does: the runner starts, shows a code, and this script,
# signed in as the local admin, allows it. The runner asks the platform every five seconds, so it ends a few after.
submits_from_a_terminal() {
  [ -x bin/compose-check/quorum-runner ] || { echo "compose-check: bin/compose-check/quorum-runner is not built: run make compose-check, which builds it." >&2; return 1; }
  at_a_terminal bin/compose-check/quorum-runner submit --url "$base" --project "$slug" internal/ingest/testdata/results/minimal.json \
    >"$work/terminal" 2>&1 &
  terminal_pid=$!

  deadline=$(($(date +%s) + terminal_seconds))
  user_code=
  while :; do
    user_code=$(terminals_code)
    [ -n "$user_code" ] && break
    if ! kill -0 "$terminal_pid" 2>/dev/null || [ "$(date +%s)" -ge "$deadline" ]; then
      echo "compose-check: the terminal showed no code; what it showed follows." >&2
      shows_the_terminal
      return 1
    fi
    sleep 1
  done
  if ! allows_the_code "$user_code"; then
    echo "compose-check: the platform did not take the code the terminal showed." >&2
    return 1
  fi
  user_code=

  while kill -0 "$terminal_pid" 2>/dev/null; do
    if [ "$(date +%s)" -ge "$deadline" ]; then
      echo "compose-check: the terminal did not end after its code was allowed; what it showed follows." >&2
      shows_the_terminal
      return 1
    fi
    sleep 1
  done
  if wait "$terminal_pid"; then
    ended=0
  else
    ended=$?
  fi
  terminal_pid=
  if [ "$ended" -ne 0 ]; then
    echo "compose-check: the terminal ended with $ended; what it showed follows." >&2
    shows_the_terminal
    return 1
  fi
  grep -q "submitted run #1 of $slug" "$work/terminal" || { echo "compose-check: the terminal did not say that it submitted run 1; what it showed follows." >&2; shows_the_terminal; return 1; }
  reads_the_run
}

sh compose/make-secrets.sh compose/secrets
compose up --build --detach || fail "building and starting the stack"

echo "compose-check: waiting for the platform (up to $wait_seconds s)…"
deadline=$(($(date +%s) + wait_seconds))
code=
while :; do
  if config_says_local; then
    code=$(consoles_code)
    [ -n "$code" ] && break
  fi
  if [ "$(date +%s)" -ge "$deadline" ]; then
    echo "compose-check: the platform was not ready after $wait_seconds s; its logs follow." >&2
    compose logs --no-color >&2 || true
    exit 1
  fi
  sleep 2
done

sign_in "$code" || fail "signing in"
reads_the_local_admin || fail "reading /v1/me"
reads_the_policy || fail "reading the policy"
adds_the_project || fail "adding a project"
submits_from_a_terminal || fail "submitting from a terminal"

echo "compose-check: built, migrated, served, signed the local admin in and took a submission from a terminal on $(uname -s)."
