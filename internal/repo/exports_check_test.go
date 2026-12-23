package repo

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The test that has a released quorum read the platform's cases, which every run of the suite skips but `make exports-check`.
const exitTest = "TestQuorumReadsTheCasesOfAProject"

func TestCIHasAReleasedQuorumReadTheCases(t *testing.T) {
	root := repoRoot(t)
	j, ok := workflows(t, root)[filepath.Join(".github", "workflows", "ci.yml")].Jobs["test-exports"]
	if !ok {
		t.Fatal("ci.yml has no test-exports job: nothing else has quorum itself read what the platform writes for it")
	}
	if !strings.Contains(j.If, "needs.changes.outputs.code == 'true'") {
		t.Errorf("test-exports runs `if: %s`, want it to run when the code changes", j.If)
	}
	if held := permissionsOf(t, "test-exports", j); len(held) != 1 || held["contents"] != "read" {
		t.Errorf("test-exports holds %v, want contents: read alone: it runs a binary and the pull request's own code", held)
	}
	if j.TimeoutMinutes == 0 {
		t.Error("test-exports has no timeout: a download that never answers would hold a runner for six hours")
	}
	at := stepRunning(j, "make exports-check")
	if at < 0 {
		t.Fatal("no step of test-exports runs make exports-check")
	}
	for i, s := range j.Steps {
		if _, given := s.Env["GH_TOKEN"]; given != (i == at) {
			t.Errorf("step %q has a GH_TOKEN: %t, want it in the step that fetches quorum alone", s.Name, given)
		}
	}
	if !strings.Contains(readFile(t, root, "internal/exports/exit_test.go"), "func "+exitTest+"(") {
		t.Errorf("internal/exports/exit_test.go has no %s, which the check names", exitTest)
	}
}

// checked is what a run of ci/exports/bench.sh did, with a gh and a make that record how they were called.
type checked struct {
	code  int
	calls []string
	out   string
}

// runTheExportsCheck runs the script with a gh whose verification exits verified, and a make that prints what the tests would and
// exits ran.
func runTheExportsCheck(t *testing.T, verified, tests, ran string) checked {
	t.Helper()
	root, bin := repoRoot(t), t.TempDir()
	for name, script := range map[string]string{
		"gh": `#!/bin/sh
echo "gh $*" >> "$CALLS"
case "$1 $2" in
  "release download") while [ $# -gt 1 ]; do case "$1" in --dir) dir=$2 ;; --pattern) asset=$2 ;; esac; shift; done; echo binary > "$dir/$asset" ;;
  "attestation verify") exit "$VERIFIED" ;;
esac
`,
		"make": `#!/bin/sh
[ -x "$QUORUM_BIN" ] && binary=executable
echo "make $* binary=${binary:-none} token=${GH_TOKEN:-none}${GITHUB_TOKEN:-}" >> "$CALLS"
echo "$TESTS"
exit "$RAN"
`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	record := filepath.Join(bin, "calls")
	cmd := exec.CommandContext(t.Context(), "sh", filepath.Join(root, "ci", "exports", "bench.sh"))
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CALLS="+record, "VERIFIED="+verified, "TESTS="+tests, "RAN="+ran, "GH_TOKEN=a-token", "GITHUB_TOKEN=a-token")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("the script did not run: %v", err)
	}
	did := checked{code: cmd.ProcessState.ExitCode(), out: string(out)}
	if data, err := os.ReadFile(record); err == nil {
		did.calls = strings.Split(strings.TrimSpace(string(data)), "\n")
	}
	return did
}

const passed = "--- PASS: " + exitTest + " (2.62s)"

func TestTheExportsCheckRunsTheNewestQuorumHeld(t *testing.T) {
	var manifest struct{ Versions []struct{ Version string } }
	if err := json.Unmarshal([]byte(readFile(t, repoRoot(t), "internal/contracts/quorum/manifest.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	newest := manifest.Versions[len(manifest.Versions)-1].Version

	did := runTheExportsCheck(t, "0", passed, "0")
	if did.code != 0 || len(did.calls) != 3 {
		t.Fatalf("the check exits %d after %q, want 0 after a download, a verification and the test\n%s", did.code, did.calls, did.out)
	}
	if want := "gh release download v" + newest + " --repo " + quorumRepository + " --pattern quorum-"; !strings.HasPrefix(did.calls[0], want) {
		t.Errorf("the check began with %q, want %q", did.calls[0], want)
	}
	if !strings.HasPrefix(did.calls[1], "gh attestation verify /") || !strings.HasSuffix(did.calls[1], " --repo "+quorumRepository) {
		t.Errorf("the check went on with %q, want the attestation of the binary verified against %s", did.calls[1], quorumRepository)
	}
	if !strings.Contains(did.calls[2], exitTest) || !strings.HasSuffix(did.calls[2], "binary=executable token=none") {
		t.Errorf("the check ended with %q, want %s run with the binary and without the token", did.calls[2], exitTest)
	}
}

func TestTheExportsCheckRunsNoQuorumItCannotVerify(t *testing.T) {
	did := runTheExportsCheck(t, "1", passed, "0")
	if did.code == 0 || slices.ContainsFunc(did.calls, func(call string) bool { return strings.HasPrefix(call, "make") }) {
		t.Errorf("the check exits %d after %q, though nothing attests the binary\n%s", did.code, did.calls, did.out)
	}
}

// go test exits 0 for a test that was skipped and for a name that no test has.
func TestTheExportsCheckFailsUnlessTheTestPassed(t *testing.T) {
	for what, ran := range map[string]struct{ tests, exit string }{
		"a skipped test":              {"--- SKIP: " + exitTest + " (0.00s)\nPASS", "0"},
		"no test to run":              {"testing: warning: no tests to run\nPASS", "0"},
		"another one's pass":          {"--- PASS: " + exitTest + "Too (0.00s)\nPASS", "0"},
		"a pass in a run that failed": {passed + "\nFAIL", "2"},
	} {
		if did := runTheExportsCheck(t, "0", ran.tests, ran.exit); did.code == 0 {
			t.Errorf("the check exits 0 after %s\n%s", what, did.out)
		}
	}
}
