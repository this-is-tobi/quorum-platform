package repo

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/goccy/go-yaml"
)

// everyCheck is what `make check` runs, in the order of its three groups.
var everyCheck = []string{
	"fmt-check", "vet", "lint", "test", "web-lint", "web-test", "generate-check", "chart-test", "chart-lint", "exports-check",
	"e2e-web-parts", "compose-check",
	"test-perf",
}

// makeStandIn is every target ci/check.sh runs: it records what it is asked and what database it is given. FAIL_<target>
// says why it fails, HOLD_<target> names a file it waits for first, SLOW names the targets that take a moment, KILL one
// whose job is killed, as something outside make check might, and LOSE one during which the run's directory goes. The
// one HANG names starts a process in a group of its own, as Playwright starts its servers, and a removal of Docker's
// that is under way, then waits on another command of Docker's, as compose-check does on `up`: asked to stop, it takes a
// moment to clean up. It records whether a Ctrl-\ would end a real make started as it was: /bin/sh says so, where bash 5
// ignores one anyway.
const makeStandIn = `#!/usr/bin/env bash
for target; do case $target in -* | *=*) ;; *) break ;; esac; done
printf 'make %s db=%s\nstart %s\n' "$*" "${QUORUM_PLATFORM_TEST_DATABASE_URL:-}" "$target" >>"$CALLS"
printf 'CI of %s: %s\n' "$target" "${CI:-}" >>"$CALLS"
hold=HOLD_${target//-/_}
while [ -n "${!hold:-}" ] && [ ! -e "${!hold}" ]; do
	# A test that fails can remove the file's directory before this has seen the file.
	[ "$SECONDS" -lt 120 ] || { echo "$target: held for too long"; exit 1; }
	sleep 0.05
done
fail=FAIL_${target//-/_}
if [ -n "${!fail:-}" ]; then echo "$target: ${!fail}"; exit 1; fi
if [ "$target" = "${KILL:-}" ]; then kill -KILL $PPID; fi
if [ "$target" = "${LOSE:-}" ]; then mv .tools/check "$CALLS.lost"; fi
if [ "$target" = "${HANG:-}" ]; then
	echo "quit $(/bin/sh -c 'kill -QUIT $$; echo ignored' || echo ends it)" >>"$CALLS"
	set -m
	sleep 300 &
	left=$!
	set +m
	mkfifo "$HUNG.fifo"
	"$AS_DOCKER" -c 'read -r -t 1 x <>"$0"; :' "$HUNG.fifo" down &
	removal=$!
	trap 'wait $removal && echo removed >>"$CALLS"; sleep 0.3; echo cleaned >>"$CALLS"; exit 1' TERM
	"$AS_DOCKER" -c 'echo "$1" >"$2.tmp" && mv "$2.tmp" "$2"; read -r -t 300 x <>"$0"' "$HUNG.fifo" "$left" "$HUNG" up
fi
case " ${SLOW:-} " in *" $target "*) sleep 1 ;; esac
echo "$target ran"
printf 'end %s\n' "$target" >>"$CALLS"
`

// dockerStandIn answers whether the test database runs: DB_RUNNING is the container Compose would list.
const dockerStandIn = `#!/bin/sh
printf 'docker %s\n' "$*" >>"$CALLS"
if [ -n "$DB_RUNNING" ]; then echo "$DB_RUNNING"; fi
`

// checkRepo is a copy of what `make check` runs, in a directory of its own: the Makefile and ci/check.sh, with make and
// docker stood in for on the PATH, so that no check, database or container starts.
type checkRepo struct {
	root, bin, calls, hung string
}

func newCheckRepo(t *testing.T, bash string) checkRepo {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	r := checkRepo{root: filepath.Join(dir, "repo"), bin: filepath.Join(dir, "bin"), calls: filepath.Join(dir, "calls"), hung: filepath.Join(dir, "hung")}
	files := map[string]string{
		filepath.Join(r.bin, "make"):   makeStandIn,
		filepath.Join(r.bin, "docker"): dockerStandIn,
	}
	for _, rel := range []string{"Makefile", "ci/check.sh"} {
		files[filepath.Join(r.root, filepath.FromSlash(rel))] = readFile(t, root, rel)
	}
	for path, content := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		writeExecutable(t, path, content)
	}
	if err := os.Symlink(bash, filepath.Join(r.bin, "bash")); err != nil {
		t.Fatal(err)
	}
	return r
}

// writeExecutable writes a file that a test may run, while no other case forks: a child forked meanwhile holds it open
// for writing until it runs its own program, and Linux will not run a file held so (golang/go#22315).
func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}

const systemBash = "/bin/bash"

// eachBash runs a test of the script under the system's bash, which on macOS is 3.2, the oldest the script is for, and
// under the one on the PATH when that is another, as `make check` finds it: Homebrew's on a Mac.
func eachBash(t *testing.T, test func(t *testing.T, bash string)) {
	t.Helper()
	t.Run("system bash", func(t *testing.T) {
		t.Parallel()
		test(t, systemBash)
	})
	path, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal("bash is not on the PATH")
	}
	system, err := os.Stat(systemBash)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(system, other) {
		t.Run("bash on the PATH", func(t *testing.T) {
			t.Parallel()
			test(t, path)
		})
	}
}

// command is the real make, in the copy, with nothing of the run this test is part of in its environment: `make check`
// runs these tests, with its own database, flags and colours set.
func (r checkRepo) command(t *testing.T, env []string, args ...string) *exec.Cmd {
	t.Helper()
	makeBin, err := exec.LookPath("make")
	if err != nil {
		t.Fatal("make is not on the PATH")
	}
	cmd := exec.CommandContext(t.Context(), makeBin, append([]string{"--no-print-directory"}, args...)...)
	cmd.Dir = r.root
	cmd.Env = slices.DeleteFunc(os.Environ(), func(set string) bool {
		key, _, _ := strings.Cut(set, "=")
		for _, prefix := range []string{"MAKE", "MFLAGS", "FAIL_", "CHECKS", "TEST_", "NO_COLOR", "HANG", "HOLD_", "KILL", "LOSE", "SLOW", "AS_DOCKER", "DB_RUNNING", "QUORUM_PLATFORM_TEST_"} {
			if strings.HasPrefix(key, prefix) {
				return true
			}
		}
		return key == "CI"
	})
	cmd.Env = append(cmd.Env, "PATH="+r.bin+string(os.PathListSeparator)+os.Getenv("PATH"), "CALLS="+r.calls, "HUNG="+r.hung)
	cmd.Env = append(cmd.Env, env...)
	return cmd
}

// run is a run of make to its end: what it printed, and whether it passed.
func (r checkRepo) run(t *testing.T, env []string, args ...string) (string, bool) {
	t.Helper()
	out, err := r.command(t, env, args...).CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("make did not run: %v", err)
	}
	return string(out), err == nil
}

// called is what the stand-ins recorded, a line each.
func (r checkRepo) called(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(r.calls)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// awaitCall waits until the stand-ins have recorded a line.
func (r checkRepo) awaitCall(t *testing.T, line string) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); !slices.Contains(r.called(t), line); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("nothing recorded %q: %q", line, r.called(t))
		}
	}
}

// runDir is where a run says its logs are, on its last line or on the one before the word of `make ci`.
func runDir(t *testing.T, out string) string {
	t.Helper()
	found := regexp.MustCompile(`(?m)^logs: (\.tools/check/\d{8}-\d{6}-\d+)$`).FindStringSubmatch(out)
	if found == nil {
		t.Errorf("the output does not say where the logs are:\n%s", out)
		return ".tools/check"
	}
	return found[1]
}

// expectLine holds the output to one line of the check's: its mark, its name, its time.
func expectLine(t *testing.T, out, mark, name string) {
	t.Helper()
	line := regexp.MustCompile(`(?m)^` + mark + ` ` + regexp.QuoteMeta(name) + ` +(\d+m)?\d+s\b`)
	if found := line.FindAllString(out, -1); len(found) != 1 {
		t.Errorf("the output has %d lines of %q marked %s, want one:\n%s", len(found), name, mark, out)
	}
}

func TestCheckRunsEveryCheckAndPrintsTheOutputOfThoseThatFail(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, []string{"FAIL_vet=an unreachable line", "FAIL_web_test=a test is red", "SLOW=test e2e-web-parts"}, "check")
		if passed {
			t.Error("make check passes with two checks that fail")
		}
		calls := r.called(t)
		for _, name := range everyCheck {
			mark := "✓"
			if name == "vet" || name == "web-test" {
				mark = "✗"
			}
			expectLine(t, out, mark, name)
			if !slices.Contains(calls, "start "+name) {
				t.Errorf("make check does not run %s", name)
			}
		}
		logs := runDir(t, out)
		for name, said := range map[string]string{"vet": "vet: an unreachable line", "web-test": "web-test: a test is red"} {
			_, after, found := strings.Cut(out, "── "+name+"  "+logs+"/"+name+".log\n")
			if !found || !strings.HasPrefix(after, said) {
				t.Errorf("the output does not give %q under %s's name and log:\n%s", said, name, out)
			}
			if logged := readFile(t, r.root, logs+"/"+name+".log"); !strings.Contains(logged, said) {
				t.Errorf("%s's log holds %q, want %q", name, logged, said)
			}
		}
		if strings.Contains(out, "lint ran") {
			t.Errorf("the output gives what a check that passed said:\n%s", out)
		}
		if logged := readFile(t, r.root, logs+"/lint.log"); !strings.Contains(logged, "lint ran") {
			t.Errorf("the log of a check that passed holds %q, want its output", logged)
		}
		last := regexp.MustCompile(`\n2 of 13 checks failed in (\d+m)?\d+s: (vet web-test|web-test vet)\nlogs: [^\n]+\n`)
		if !last.MatchString(out) {
			t.Errorf("the output does not end with the count, the time, the names and the logs:\n%s", out)
		}
		if strings.ContainsAny(out, "\r\x1b") {
			t.Errorf("an output that is no terminal holds a rewritten line or a colour: %q", out)
		}

		// The order of the groups is what keeps two of them off the database, the embedded app and the processor.
		at := func(line string) int {
			t.Helper()
			i := slices.Index(calls, line)
			if i < 0 {
				t.Fatalf("nothing recorded %q in %q", line, calls)
			}
			return i
		}
		for _, name := range everyCheck[:10] {
			if start := at("start " + name); start < at("end web-install") || start < at("end chart-deps") || start < at("end test-db-up") {
				t.Errorf("%s starts before what the checks install and start once is there", name)
			}
		}
		for _, order := range [][2]string{{"end test", "start e2e-web-parts"}, {"end test", "start compose-check"}, {"end e2e-web-parts", "start test-perf"}, {"end compose-check", "start test-perf"}, {"end test-perf", "start test-db-down"}} {
			if at(order[0]) > at(order[1]) {
				t.Errorf("%q comes after %q", order[0], order[1])
			}
		}
		for _, once := range []string{"web-install", "chart-deps", "test-db-up", "test-db-down"} {
			if n := len(slices.DeleteFunc(slices.Clone(calls), func(line string) bool { return line != "start "+once })); n != 1 {
				t.Errorf("make check runs %s %d times, want once", once, n)
			}
		}
		// `make test` removes the database when it ends unless it is given one, and exports-check and test-perf call it.
		for _, name := range []string{"test TEST_PACKAGES=4", "exports-check", "test-perf"} {
			given := regexp.MustCompile(`^make --no-print-directory ` + name + ` db=postgres://postgres:[^@]+@127\.0\.0\.1:55432/postgres\?sslmode=disable$`)
			if !slices.ContainsFunc(calls, given.MatchString) {
				t.Errorf("make check runs no %q on the test database it started:\n%s", name, strings.Join(calls, "\n"))
			}
		}
	})
}

func TestCheckPrintsOneLineForEachCheckThatPasses(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, nil, "check", "CHECKS=web-test web-lint")
		if !passed {
			t.Errorf("make check fails:\n%s", out)
		}
		expectLine(t, out, "✓", "web-lint")
		expectLine(t, out, "✓", "web-test")
		if want := regexp.MustCompile(`^(✓ web-(lint|test) +\d+s\n){2}\n2 checks passed in \d+s\nlogs: \.tools/check/[0-9-]+\n$`); !want.MatchString(out) {
			t.Errorf("make check prints %q, want a line each, the count and the logs", out)
		}
		var ran []string
		for _, call := range r.called(t) {
			if target, found := strings.CutPrefix(call, "start "); found {
				ran = append(ran, target)
			}
			if strings.HasPrefix(call, "docker ") {
				t.Errorf("checks of the web app alone run %q", call)
			}
		}
		slices.Sort(ran)
		if want := []string{"web-install", "web-lint", "web-test"}; !slices.Equal(ran, want) {
			t.Errorf("make check of the web app runs %v, want %v", ran, want)
		}
	})
}

// Two runs in one tree share nothing: one that passes, and ends while another still runs, does not answer for it.
func TestARunDoesNotReadAnothersResults(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		release := filepath.Join(t.TempDir(), "release")
		let := func() {
			if err := os.WriteFile(release, nil, 0o600); err != nil {
				t.Error(err)
			}
		}
		t.Cleanup(let)
		var first bytes.Buffer
		cmd := r.command(t, []string{"HOLD_web_test=" + release, "FAIL_web_test=red in the first run alone"}, "check", "CHECKS=web-test")
		cmd.Stdout, cmd.Stderr = &first, &first
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() { ended <- cmd.Wait() }()
		r.awaitCall(t, "start web-test")

		second, passed := r.run(t, nil, "check", "CHECKS=web-test")
		if !passed {
			t.Errorf("the second run fails:\n%s", second)
		}
		let()
		select {
		case err := <-ended:
			if err == nil {
				t.Errorf("the first run passes, its own check having failed:\n%s", first.String())
			}
		case <-time.After(time.Minute):
			t.Fatal("the first run does not end")
		}
		expectLine(t, first.String(), "✗", "web-test")
		if !strings.Contains(first.String(), "web-test: red in the first run alone") {
			t.Errorf("the first run does not give what its own check said:\n%s", first.String())
		}
		if logs := runDir(t, second); logs == runDir(t, first.String()) {
			t.Errorf("both runs write into %s", logs)
		} else if said := readFile(t, r.root, logs+"/web-test.log"); said != "web-test ran\n" {
			t.Errorf("the second run's log holds %q, want what its own check said", said)
		}
	})
}

// A run keeps the ten newest directories of the runs before it, and that of any run still going, removes the older ones,
// and nothing else.
func TestCheckKeepsTheLastRunsAndThoseStillGoing(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		logs := filepath.Join(r.root, ".tools", "check")
		// This test's process goes on; no process has the number 999999999, on macOS or on Linux.
		going := fmt.Sprintf("20190101-000000-%d", os.Getpid())
		var ended []string
		for i := 1; i <= 12; i++ {
			ended = append(ended, fmt.Sprintf("20200101-0000%02d-999999999", i))
		}
		// Not a run's directory: another name, or a file.
		others := []string{"notes", "20180101-000000-999999999.old"}
		for _, name := range slices.Concat([]string{going}, ended, others) {
			if err := os.MkdirAll(filepath.Join(logs, name), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(logs, name, "vet.log"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range []string{"vet.log", "20180101-000000-999999999"} {
			if err := os.WriteFile(filepath.Join(logs, name), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			others = append(others, name)
		}

		out, passed := r.run(t, nil, "check", "CHECKS=vet")
		if !passed {
			t.Fatalf("make check fails:\n%s", out)
		}
		want := slices.Concat([]string{going, filepath.Base(runDir(t, out))}, ended[2:], others)
		slices.Sort(want)
		entries, err := os.ReadDir(logs)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, entry := range entries {
			got = append(got, entry.Name())
		}
		if !slices.Equal(got, want) {
			t.Errorf("after a run the logs hold\n%q, want\n%q", got, want)
		}
	})
}

func TestACheckKilledFromOutsideIsRed(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, []string{"KILL=vet"}, "check", "CHECKS=vet web-test")
		if passed {
			t.Errorf("make check passes with a check that was killed:\n%s", out)
		}
		expectLine(t, out, "✗", "vet")
		expectLine(t, out, "✓", "web-test")
	})
}

// A check whose log cannot be opened is not run, and is never a pass: bash 3.2 goes on past the failed redirection of a
// group of commands, `set -e` or not. Here the run's directory goes during a check of the first group, as removing
// .tools beside a run would take it. The database the run started is removed even so.
func TestACheckWhoseLogCannotBeOpenedIsRed(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, []string{"LOSE=test"}, "check", "CHECKS=test compose-check")
		if passed {
			t.Errorf("make check passes with a check it did not run:\n%s", out)
		}
		expectLine(t, out, "✓", "test")
		expectLine(t, out, "✗", "compose-check")
		if !strings.Contains(out, "1 of 2 checks failed") {
			t.Errorf("the output does not end with what failed:\n%s", out)
		}
		calls := r.called(t)
		if slices.Contains(calls, "start compose-check") {
			t.Errorf("compose-check ran, so its log could be opened and this test shows nothing: %q", calls)
		}
		if !slices.Contains(calls, "end test-db-down") {
			t.Errorf("the database the run started is left running: %q", calls)
		}
	})
}

// bash 3.2 ends a script with 0 when `set -u` stops it and it has an EXIT trap: a run that stopped short of its end,
// here on a name it was never given, must not read as a pass.
func TestARunThatStopsShortDoesNotPass(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		const last = "\ngroup \"$alone\"\n"
		script := readFile(t, r.root, "ci/check.sh")
		if strings.Count(script, last) != 1 {
			t.Fatalf("ci/check.sh does not run its last group with %q", last)
		}
		script = strings.Replace(script, last, last+"echo \"$missed\"\n", 1)
		if err := os.WriteFile(filepath.Join(r.root, "ci", "check.sh"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		out, passed := r.run(t, nil, "check", "CHECKS=vet")
		if passed || !strings.Contains(out, "missed: unbound variable") {
			t.Errorf("make check passes %t and says %q, want it to fail on the name", passed, out)
		}
	})
}

func TestCheckRefusesANameItDoesNotKnow(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, nil, "check", "CHECKS=lint web-tests")
		if passed || !strings.Contains(out, "no check is named web-tests") || !strings.Contains(out, strings.Join(everyCheck, " ")) {
			t.Errorf("make check of an unknown name passes %t and says %q, want it refused with the list of the known ones", passed, out)
		}
		if calls := r.called(t); calls != nil {
			t.Errorf("it runs %q first, want nothing run", calls)
		}
	})
}

// A tool that is missing fails the step that needs it first: the checks behind it fail with what it said, and are not run.
func TestACheckFailsWithWhatItsPreparationSaid(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, []string{"FAIL_chart_deps=helm: command not found"}, "check", "CHECKS=chart-test chart-lint web-test")
		if passed {
			t.Error("make check passes where the chart's dependency is not fetched")
		}
		expectLine(t, out, "✗", "chart-test")
		expectLine(t, out, "✗", "chart-lint")
		expectLine(t, out, "✓", "web-test")
		if n := strings.Count(out, "chart-deps: helm: command not found"); n != 2 {
			t.Errorf("the output gives what chart-deps said %d times, want under each of the two checks:\n%s", n, out)
		}
		if calls := r.called(t); slices.Contains(calls, "start chart-test") || slices.Contains(calls, "start chart-lint") {
			t.Errorf("a check runs after its preparation failed, each fetching into the same folder: %q", calls)
		}
	})
}

func TestCheckSaysThatAnotherLinterHoldsTheLock(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, []string{"FAIL_lint=Error: parallel golangci-lint is running"}, "check", "CHECKS=lint")
		if passed || !regexp.MustCompile(`(?m)^✗ lint +\d+s +another golangci-lint runs on this machine`).MatchString(out) {
			t.Errorf("make check passes %t and prints %q, want lint's line to say that another golangci-lint runs", passed, out)
		}
	})
}

// Bun's test runner accepts a leftover `.only` unless CI is set, and passes its file with the other tests not run: make
// check asks for CI's verdict. The other checks are left as they are: with CI set, e2e-web-parts prints the log of every
// part.
func TestCheckRunsTheWebTestsAsCIDoes(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, nil, "check", "CHECKS=web-test e2e-web-parts")
		if !passed {
			t.Fatalf("make check fails:\n%s", out)
		}
		calls := r.called(t)
		for _, want := range []string{"CI of web-test: true", "CI of e2e-web-parts: "} {
			if !slices.Contains(calls, want) {
				t.Errorf("make check does not record %q: %q", want, calls)
			}
		}
	})
}

// CI's Test web job is the test-vitest.yml of this-is-tobi/github-workflows. It runs where web/package.json holds the
// word "vitest", and is skipped otherwise, which passes: the type check, knip and the check of the generated types go
// with it, as its pre-command. It runs the "test" script, or Vitest itself where there is none. The tests run on Bun's
// own runner; vitest stays for the types the specs are checked against, and for this. Two workers at most: they run
// beside Go's and Playwright's.
func TestCIStillRunsTheWebTests(t *testing.T) {
	t.Parallel()
	var manifest struct{ Scripts, DevDependencies map[string]string }
	if err := json.Unmarshal([]byte(readFile(t, repoRoot(t), "web/package.json")), &manifest); err != nil {
		t.Fatalf("web/package.json: %v", err)
	}
	if _, named := manifest.DevDependencies["vitest"]; !named {
		t.Error(`web/package.json names no "vitest": CI's Test web job would be skipped, and pass`)
	}
	if got, want := manifest.Scripts["test"], "bun test --parallel=2"; got != want {
		t.Errorf("web/package.json's test script is %q, want %q: a fresh global for every file, two workers at most", got, want)
	}
}

// The lint preset turns the rule against a leftover `.only`, and others, into warnings or off in a shell an editor
// opened, unless CI is set: web-lint gives CI's verdict wherever it is run. It runs the lint, vue-tsc and knip side by
// side, each to its end, so that one run says what each of them finds, and it fails when any one of them does.
func TestWebLintLintsAsCIDoes(t *testing.T) {
	t.Parallel()
	// The recipe names three scripts and the stand-in below runs none of them, so what each one runs is held too: a
	// script that hides its failure, or runs another tool, would leave every case below green.
	var manifest struct{ Scripts map[string]string }
	if err := json.Unmarshal([]byte(readFile(t, repoRoot(t), "web/package.json")), &manifest); err != nil {
		t.Fatalf("web/package.json: %v", err)
	}
	for name, script := range map[string]string{"lint": "bun lint", "knip": "knip"} {
		if got := manifest.Scripts[name]; got != script {
			t.Errorf("web/package.json's %q script is %q, want %q", name, got, script)
		}
	}
	// compile is one vue-tsc run a project, joined by && alone, so that the first that fails fails the script.
	typeCheck := regexp.MustCompile(`^vue-tsc --noEmit(?: -p ([\w./-]+))?$`)
	var projects []string
	for _, step := range strings.Split(manifest.Scripts["compile"], "&&") {
		step = strings.TrimSpace(step)
		if m := typeCheck.FindStringSubmatch(step); m != nil {
			projects = append(projects, m[1])
		} else {
			t.Errorf("web/package.json's compile script has the step %q, want vue-tsc --noEmit runs joined by && alone", step)
		}
	}
	for _, project := range []string{"", "tsconfig.node.json", "e2e/tsconfig.json"} {
		if !slices.Contains(projects, project) {
			t.Errorf("web/package.json's compile script does not type check %s", cmp.Or(project, "the app"))
		}
	}
	// The stand-in fails when the script it is told to is among those it is asked for, however it is asked: a recipe
	// that runs them one by one and keeps only the last one's exit code is caught too.
	const bunStandIn = "#!/bin/sh\necho \"bun $* CI=$CI\" >>\"$CALLS\"\n" +
		"for arg; do [ \"$arg\" != \"$BUN_FAILS\" ] || exit 1; done\n"
	const want = "bun run --parallel --no-exit-on-error lint compile knip CI=true"
	for _, failing := range []string{"", "lint", "compile", "knip"} {
		t.Run(cmp.Or(failing, "none")+" fails", func(t *testing.T) {
			t.Parallel()
			r := newCheckRepo(t, systemBash)
			writeExecutable(t, filepath.Join(r.bin, "bun"), bunStandIn)
			if err := os.Mkdir(filepath.Join(r.root, "web"), 0o700); err != nil {
				t.Fatal(err)
			}
			out, passed := r.run(t, []string{"VSCODE_PID=1", "BUN_FAILS=" + failing}, "web-lint")
			if passed != (failing == "") {
				t.Errorf("make web-lint passes %t when %q fails:\n%s", passed, failing, out)
			}
			if calls := r.called(t); !slices.Contains(calls, want) {
				t.Errorf("make web-lint runs %q, want %q: the lint, vue-tsc and knip, each to its end, with CI set", calls, want)
			}
		})
	}
}

// The chart's dependency is fetched unless the one archive there is of the version Chart.lock names, so that after a bump
// of Chart.lock the chart is tested here on what CI tests it on. The archives of other versions are helm's to delete:
// `helm dependency build` does, once it has fetched what Chart.lock names.
func TestChartDepsFetchesTheVersionChartLockNames(t *testing.T) {
	t.Parallel()
	const chart = "charts/quorum-platform"
	locked := readFile(t, repoRoot(t), chart+"/Chart.lock")
	var lock struct {
		Dependencies []struct{ Name, Version string }
	}
	if err := yaml.Unmarshal([]byte(locked), &lock); err != nil {
		t.Fatal(err)
	}
	if len(lock.Dependencies) != 1 || lock.Dependencies[0].Name != "cluster" {
		t.Fatalf("Chart.lock names %v: chart-deps looks for the archive of the one dependency, cluster", lock.Dependencies)
	}
	wanted := "cluster-" + lock.Dependencies[0].Version + ".tgz"
	const old = "cluster-0.0.1.tgz"
	for _, tc := range []struct {
		name    string
		there   []string
		fetches bool
	}{
		{name: "no archive", fetches: true},
		{name: "the lock's", there: []string{wanted}},
		{name: "another version's", there: []string{old}, fetches: true},
		{name: "another beside the lock's", there: []string{wanted, old}, fetches: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newCheckRepo(t, systemBash)
			archives := filepath.Join(r.root, filepath.FromSlash(chart), "charts")
			if err := os.MkdirAll(archives, 0o700); err != nil {
				t.Fatal(err)
			}
			files := map[string]string{
				filepath.Join(r.bin, "helm"):                        "#!/bin/sh\necho \"helm $*\" >>\"$CALLS\"\n",
				filepath.Join(filepath.Dir(archives), "Chart.lock"): locked,
			}
			for _, name := range tc.there {
				files[filepath.Join(archives, name)] = ""
			}
			for path, content := range files {
				writeExecutable(t, path, content)
			}

			out, passed := r.run(t, nil, "chart-deps")
			if !passed {
				t.Fatalf("make chart-deps fails:\n%s", out)
			}
			var want []string
			if tc.fetches {
				want = []string{"helm dependency build " + chart}
			}
			if calls := r.called(t); !slices.Equal(calls, want) {
				t.Errorf("with %v there, make chart-deps calls %q, want %q", tc.there, calls, want)
			}
		})
	}
}

// The end of a run, passing or not, looks with ps for what it started, and takes the database down after: a run that
// cannot find ps starts nothing.
func TestCheckWithoutPsStartsNothing(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		// The other tools a run that passes calls, on a PATH that holds nothing else.
		for _, tool := range []string{"awk", "date", "dirname", "mkdir", "sleep", "tr"} {
			path, err := exec.LookPath(tool)
			if err != nil {
				t.Fatalf("%s is not on the PATH", tool)
			}
			if err := os.Symlink(path, filepath.Join(r.bin, tool)); err != nil {
				t.Fatal(err)
			}
		}
		out, passed := r.run(t, []string{"PATH=" + r.bin}, "check", "CHECKS=test")
		if passed || !strings.Contains(out, "check: ps is not found") {
			t.Errorf("make check without ps passes %t and says %q, want it refused, ps named", passed, out)
		}
		if calls := r.called(t); calls != nil {
			t.Errorf("it runs %q first, want nothing run", calls)
		}
	})
}

// The test database is one for the machine: one that runs is someone's, and the check, which removes the one it
// starts, leaves it alone.
func TestCheckLeavesADatabaseItDidNotStart(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, []string{"DB_RUNNING=4f2a"}, "check", "CHECKS=test web-test")
		if passed || !strings.Contains(out, "the test database is already running") {
			t.Errorf("make check passes %t and says %q, want it refused", passed, out)
		}
		if calls := r.called(t); len(calls) != 1 || !strings.HasPrefix(calls[0], "docker compose -f compose.test.yaml ps") {
			t.Errorf("it runs %q, want only the question whether the database runs", calls)
		}

		r = newCheckRepo(t, bash)
		theirs := "postgres://postgres@db.example.com/postgres"
		out, passed = r.run(t, []string{"DB_RUNNING=4f2a", "QUORUM_PLATFORM_TEST_DATABASE_URL=" + theirs}, "check", "CHECKS=test")
		calls := r.called(t)
		if !passed || !slices.Contains(calls, "make --no-print-directory test TEST_PACKAGES=4 db="+theirs) {
			t.Errorf("with a database named, make check passes %t and runs %q, want the tests on that one:\n%s", passed, calls, out)
		}
		if slices.ContainsFunc(calls, func(line string) bool {
			return strings.HasPrefix(line, "docker ") || strings.Contains(line, "test-db-")
		}) {
			t.Errorf("with a database named, the tests touch the throwaway one: %q", calls)
		}
	})
}

func TestCheckStopsWhatItStartedWhenInterrupted(t *testing.T) {
	t.Parallel()
	// make check runs these tests in a background job, which ignores SIGINT and SIGQUIT, and a child inherits that unless
	// this process handles the signals: without it, the Ctrl-C below would reach nothing. SIGPIPE likewise.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGPIPE)
	t.Cleanup(func() { signal.Stop(interrupts) })

	ctrlC := func(pid int) error { return syscall.Kill(-pid, syscall.SIGINT) }
	for _, interrupt := range []struct {
		name string
		// send stops the run, if a signal does.
		send func(pid int) error
		// gone is for a run whose output is a pipe that nothing reads any more.
		gone bool
	}{
		// What a kill of the make alone does, which leaves the children of a check's make to the script.
		{name: "a kill of make", send: func(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }},
		// What Ctrl-C does: the signal reaches every process of the terminal's group.
		{name: "Ctrl-C", send: ctrlC},
		// Ctrl-\, which reaches them too and which bash, left to itself, ignores.
		{name: "Ctrl-\\", send: func(pid int) error { return syscall.Kill(-pid, syscall.SIGQUIT) }},
		// What `make check 2>&1 | tee log` makes of it: the Ctrl-C ends tee too, and the next write fails.
		{name: "Ctrl-C with the reader gone", send: ctrlC, gone: true},
		// What `make check | head` does: the first write after head ends fails, here once a check that was held back ends.
		{name: "the reader gone", gone: true},
	} {
		t.Run(interrupt.name, func(t *testing.T) {
			t.Parallel()
			eachBash(t, func(t *testing.T, bash string) {
				r := newCheckRepo(t, bash)
				// bash under the name a Docker command's process is found by.
				asDocker := filepath.Join(t.TempDir(), "docker")
				if err := os.Symlink(systemBash, asDocker); err != nil {
					t.Fatal(err)
				}
				env := []string{"HANG=test", "AS_DOCKER=" + asDocker}
				release := filepath.Join(t.TempDir(), "release")
				if interrupt.send == nil {
					env = append(env, "HOLD_web_test="+release)
				}
				cmd := r.command(t, env, "check", "CHECKS=web-test test")
				var out bytes.Buffer
				cmd.Stdout, cmd.Stderr = &out, &out
				var reader io.Closer
				if interrupt.gone {
					read, write, err := os.Pipe()
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _, _ = read.Close(), write.Close() })
					cmd.Stdout, cmd.Stderr, reader = write, write, read
				}
				cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
				cmd.WaitDelay = 30 * time.Second
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				// What a failing run would leave behind goes with the test.
				t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
				ended := make(chan error, 1)
				go func() { ended <- cmd.Wait() }()

				var hung int
				for deadline := time.Now().Add(time.Minute); hung == 0; time.Sleep(10 * time.Millisecond) {
					if data, err := os.ReadFile(r.hung); err == nil {
						hung, _ = strconv.Atoi(strings.TrimSpace(string(data)))
					}
					if time.Now().After(deadline) {
						_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
						<-ended
						t.Fatalf("the check that waits never started:\n%s", out.String())
					}
				}
				// The process the check left in a group of its own, which this test stops itself if make check did not.
				t.Cleanup(func() { _ = syscall.Kill(hung, syscall.SIGKILL) })
				if reader != nil {
					if err := reader.Close(); err != nil {
						t.Fatal(err)
					}
				}
				if interrupt.send != nil {
					if err := interrupt.send(cmd.Process.Pid); err != nil {
						t.Fatal(err)
					}
				} else if err := os.WriteFile(release, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				select {
				case err := <-ended:
					if err == nil || errors.Is(err, exec.ErrWaitDelay) {
						t.Errorf("make check ends with %v, want a failure and nothing left that holds its output:\n%s", err, out.String())
					}
				case <-time.After(2 * time.Minute):
					_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
					t.Fatalf("make check does not end:\n%s", out.String())
				}

				// make can end before the script does, when what it says has nowhere to go: the script is waited for.
				stopped := func() bool {
					return syscall.Kill(hung, 0) != nil && slices.Contains(r.called(t), "end test-db-down")
				}
				for deadline := time.Now().Add(20 * time.Second); !stopped() && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
				}
				if syscall.Kill(hung, 0) == nil {
					t.Errorf("a process a check started still runs after make check ended:\n%s", out.String())
				}
				calls := r.called(t)
				// A make that a Ctrl-\ ended would leave what it started with no parent to be found by.
				if !slices.Contains(calls, "quit ignored") {
					t.Errorf("a check's make is not started with Ctrl-\\ ignored: %q", calls)
				}
				// A `docker compose down` cut short leaves its containers.
				if !slices.Contains(calls, "removed") {
					t.Errorf("a removal of Docker's under way at the interrupt is stopped: %q", calls)
				}
				// Any other command of Docker's is asked to stop, so that what waits on it can clean up.
				cleaned, down := slices.Index(calls, "cleaned"), slices.Index(calls, "start test-db-down")
				if cleaned < 0 || down < cleaned || !slices.Contains(calls, "end test-db-down") {
					t.Errorf("a check is not given the time to clean up, or the database is not removed after it: %q", calls)
				}
				if !interrupt.gone && !strings.Contains(out.String(), "interrupted") {
					t.Errorf("the output does not say that the run was interrupted:\n%s", out.String())
				}
			})
		})
	}
}

func TestMakeCIRunsTheGoGatesAndPointsAtMakeCheck(t *testing.T) {
	t.Parallel()
	eachBash(t, func(t *testing.T, bash string) {
		r := newCheckRepo(t, bash)
		out, passed := r.run(t, nil, "ci")
		if !passed || !strings.Contains(out, "make check") {
			t.Errorf("make ci passes %t and says %q, want it to pass and to name make check for the rest", passed, out)
		}
		calls := r.called(t)
		for _, name := range []string{"fmt-check", "vet", "lint", "test"} {
			if !slices.Contains(calls, "start "+name) {
				t.Errorf("make ci does not run %s: %q", name, calls)
			}
			expectLine(t, out, "✓", name)
		}
	})
}

// notInMakeCheck are the targets ci.yml runs that `make check` does not run by name, and why.
var notInMakeCheck = map[string]string{
	"sqlc-check":    "generate-check runs it, as its prerequisite",
	"build":         "e2e-web-parts builds before it runs",
	"e2e-kind-test": "it needs a cluster",
}

// makeTargets are the targets a script's calls of make name: in each of its commands, the words after `make` but for
// flags, settings and redirections.
func makeTargets(script string) []string {
	quoted := regexp.MustCompile(`"[^"]*"|'[^']*'`)
	comment := regexp.MustCompile(`(^|\s)#.*`)
	separator := regexp.MustCompile(`[;&|()]`)
	redirection := regexp.MustCompile(`^\d*[<>]+`)
	target := regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	var targets []string
	for _, line := range strings.Split(strings.ReplaceAll(script, "\\\n", " "), "\n") {
		// A string is what a command is given, not a command, unless it substitutes one.
		line = quoted.ReplaceAllStringFunc(line, func(text string) string {
			if text[0] == '"' && strings.Contains(text, "$(") {
				return text
			}
			return ""
		})
		for _, command := range separator.Split(comment.ReplaceAllString(line, ""), -1) {
			words := strings.Fields(command)
			from := slices.Index(words, "make")
			if from < 0 {
				continue
			}
			for i := from + 1; i < len(words); i++ {
				switch word := words[i]; {
				case word == "-C":
					i++
				case redirection.MatchString(word):
					// `> log` names its file in the next word.
					if redirection.FindString(word) == word {
						i++
					}
				case target.MatchString(word):
					targets = append(targets, word)
				}
			}
		}
	}
	return targets
}

func TestMakeTargetsReadsTheCallsOfAScript(t *testing.T) {
	for script, want := range map[string][]string{
		"make sqlc-check && make brand-new":                 {"sqlc-check", "brand-new"},
		"make brand-new; echo done":                         {"brand-new"},
		"make brand-new;make vet":                           {"brand-new", "vet"},
		"if ! make brand-new; then":                         {"brand-new"},
		"out=$(make brand-new)":                             {"brand-new"},
		`out="$(make -C web brand-new)"`:                    {"brand-new"},
		"(cd web && make brand-new) | tee log":              {"brand-new"},
		"make $FLAGS brand-new":                             {"brand-new"},
		"make -j4 V=1 brand-new >make.log 2>&1 && echo ok":  {"brand-new"},
		"make brand-new > out 2> errors":                    {"brand-new"},
		"make brand-new \\\n  other-new # and not-a-target": {"brand-new", "other-new"},
		`echo "run make check"`:                             nil,
		"# make commented":                                  nil,
	} {
		if got := makeTargets(script); !slices.Equal(got, want) {
			t.Errorf("makeTargets(%q) = %q, want %q", script, got, want)
		}
	}
}

// What CI runs through make, a laptop runs through `make check`: a target added to the workflow and to neither the
// check nor the list above is one a person learns of from a red pipeline.
func TestEveryMakeTargetCIRunsIsInMakeCheck(t *testing.T) {
	t.Parallel()
	var inCI []string
	for id, j := range workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "ci.yml")].Jobs {
		var scripts []string
		for _, value := range j.With {
			if script, ok := value.(string); ok {
				scripts = append(scripts, script)
			}
		}
		for _, s := range j.Steps {
			scripts = append(scripts, s.Run)
		}
		for _, script := range scripts {
			for _, target := range makeTargets(script) {
				if !slices.Contains(inCI, target) {
					inCI = append(inCI, target)
					t.Logf("%s runs make %s", id, target)
				}
			}
		}
	}
	// The reading is held to what it must find, a call after flags and settings among them: one that found nothing
	// would hold nothing.
	for _, known := range []string{"test", "test-perf", "e2e-web-parts", "e2e-kind-test", "build", "test-db-up"} {
		if !slices.Contains(inCI, known) {
			t.Fatalf("ci.yml is read as running %v, without %s", inCI, known)
		}
	}

	r := newCheckRepo(t, systemBash)
	if out, passed := r.run(t, nil, "check"); !passed {
		t.Fatalf("make check fails:\n%s", out)
	}
	calls := r.called(t)
	for _, target := range inCI {
		ran := slices.Contains(calls, "start "+target)
		why, listed := notInMakeCheck[target]
		switch {
		case !ran && !listed:
			t.Errorf("ci.yml runs make %s, which `make check` does not run: add it to ci/check.sh, or to notInMakeCheck with why not", target)
		case ran && listed:
			t.Errorf("make check runs %s, which notInMakeCheck lists as left out: %s", target, why)
		}
	}
	for target := range notInMakeCheck {
		if !slices.Contains(inCI, target) {
			t.Errorf("notInMakeCheck lists %s, which ci.yml no longer runs", target)
		}
	}
}
