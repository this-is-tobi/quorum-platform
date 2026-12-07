#!/bin/sh
# Builds the Compose stack, starts it, signs the local admin in and stops it, as `make compose-check` and CI's
# test-compose job do, so that the one-machine path is tried on a Linux runner for every change to the code.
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
set -eu

project=quorum-platform-check
base=http://localhost:8080
wait_seconds=300

cd "$(dirname "$0")/../.."

compose() {
  docker compose -p "$project" "$@"
}

if curl -s -o /dev/null --max-time 3 "$base/v1/config"; then
  echo "compose-check: something already answers on localhost:8080: stop it first (make compose-down)." >&2
  exit 1
fi

work=$(mktemp -d)
cleanup() {
  compose down --volumes --remove-orphans || true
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

echo "compose-check: built, migrated, served and signed the local admin in on $(uname -s)."
