#!/bin/sh
# Has quorum itself read the cases the platform writes for it, as `make exports-check` and CI's test-exports job do: a file that
# holds to quorum's schema can still be one that quorum refuses.
#
# The quorum is the newest release the platform holds the contracts of. Its binary is fetched into a directory of this script's own
# and runs only once its attestation says that quorum's workflow built it: a checksum beside it would come from whoever put it there.
# gh asks for a token, GH_TOKEN on a runner, which nothing after gh is given.
#
# The test makes a repository of two commits, labels a finding of each, and asks for a dry run, which calls no model.
set -eu

repository=this-is-tobi/quorum
test=TestQuorumReadsTheCasesOfAProject

cd "$(dirname "$0")/../.."

case "$(uname -s) $(uname -m)" in
  "Linux x86_64") asset=quorum-linux-x64 ;;
  "Linux aarch64") asset=quorum-linux-arm64 ;;
  "Darwin arm64") asset=quorum-darwin-arm64 ;;
  "Darwin x86_64") asset=quorum-darwin-x64 ;;
  *)
    echo "exports-check: quorum releases no binary for $(uname -s) $(uname -m)." >&2
    exit 1
    ;;
esac
version=$(jq -er '.versions[-1].version' internal/contracts/quorum/manifest.json)

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

echo "exports-check: fetching $asset of quorum $version"
gh release download "v$version" --repo "$repository" --pattern "$asset" --dir "$work"
gh attestation verify "$work/$asset" --repo "$repository"
unset GH_TOKEN GITHUB_TOKEN
chmod u+x "$work/$asset"

status=0
QUORUM_BIN="$work/$asset" make --no-print-directory test TEST_FLAGS="-v -count=1 -run $test" GOPKGS=./internal/exports \
  >"$work/out" 2>&1 || status=$?
cat "$work/out"
if [ "$status" -ne 0 ]; then
  exit "$status"
fi
# go test exits 0 for a test that was skipped, and for a name that no test has.
if ! grep -qF -- "--- PASS: $test (" "$work/out"; then
  echo "exports-check: $test did not run." >&2
  exit 1
fi
