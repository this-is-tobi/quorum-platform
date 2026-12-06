#!/bin/sh
# Shows what the pods of a kind cluster logged, and what the cluster says of them, for the two callers that run it
# when their test failed: a failed run with no logs teaches nothing.
# usage: logs.sh <directory>   saves it into the directory (`make e2e-kind`, before it deletes the cluster)
#        logs.sh -             prints it on standard output (CI's test-kind job, whose runner is gone at the end)
#
# Like deploy.sh it reads nothing of a cluster but the two deploy.sh deploys into, by the same check. It reads
# pods, events and logs and never a Secret. What the pods log holds no secret: the platform logs none (a test holds
# that), and the test provider logs its users' subject, name and email and where it serves, never a client secret,
# a token, a code or a key. The directory must be under the repository's git-ignored .tools, and a run replaces what
# the one before left there: it is removed and written again, so any other is refused before anything is read.
set -eu
umask 077

here=$(cd "$(dirname "$0")" && pwd -P)
root=$(cd "$here/../.." && pwd -P)
tools=$root/.tools

# The clusters deploy.sh deploys into, and the only ones this script reads: a name that merely starts with kind-
# would also be a cluster of somebody else's, such as another project's.
clusters="kind-quorum-platform-e2e kind-chart-testing"

[ $# -eq 1 ] || {
  printf '%s\n' "usage: logs.sh <directory under .tools | ->" >&2
  exit 2
}
directory=$1

# The directory's parent is resolved, links and .. steps included, and must be .tools or under it.
if [ "$directory" != - ]; then
  parent=$(cd "$(dirname "$directory")" 2>/dev/null && pwd -P) || parent=
  leaf=$(basename "$directory")
  case "$parent/" in
  "$tools"/*) ;;
  *) parent= ;;
  esac
  case "$leaf" in
  . | .. | /) parent= ;;
  esac
  [ -n "$parent" ] || {
    printf '%s\n' "logs.sh: '$directory' is not a directory under $tools, the repository's git-ignored .tools: it removes and writes nothing outside it." >&2
    exit 1
  }
  directory=$parent/$leaf
fi

context=$(kubectl config current-context 2>/dev/null || true)
allowed=no
for cluster in $clusters; do
  if [ "$context" = "$cluster" ]; then
    allowed=yes
  fi
done
[ "$allowed" = yes ] || {
  printf '%s\n' "logs.sh: the current kubectl context is '${context:-none}', which is not one of the kind clusters deploy.sh deploys into ($clusters): it reads nothing of it." >&2
  exit 1
}

pods() { kubectl get pods --all-namespaces --no-headers --output custom-columns=NAMESPACE:.metadata.namespace,NAME:.metadata.name 2>/dev/null; }
logs() { kubectl --namespace "$1" logs "$2" --all-containers --prefix --tail=200 2>&1 || true; }

if [ "$directory" = - ]; then
  printf '%s\n' "--- pods"
  kubectl get pods --all-namespaces --output wide 2>&1 || true
  printf '%s\n' "--- events"
  kubectl get events --all-namespaces --sort-by=.lastTimestamp 2>&1 || true
  pods | while read -r namespace name; do
    printf '%s\n' "--- logs of $namespace/$name"
    logs "$namespace" "$name"
  done
  exit 0
fi

rm -rf "$directory"
mkdir -p "$directory"
kubectl get pods --all-namespaces --output wide >"$directory/pods.txt" 2>&1 || true
kubectl get events --all-namespaces --sort-by=.lastTimestamp >"$directory/events.txt" 2>&1 || true
pods | while read -r namespace name; do
  logs "$namespace" "$name" >"$directory/$namespace.$name.log"
done
printf '%s\n' "logs.sh: the pods' logs are in $directory"
