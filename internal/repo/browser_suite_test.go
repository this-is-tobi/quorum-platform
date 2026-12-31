package repo

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// browserPart is one name of e2e-web's BROWSERS, a browser and the part of its tests a job runs: chromium-2-of-5.
var browserPart = regexp.MustCompile(`^([a-z]+)-([1-9][0-9]*)-of-([1-9][0-9]*)$`)

// sharedViews is the describe of a11y.spec.ts whose tests web/e2e/part.sh deals out one at a time.
const sharedViews = "the views of the shared server"

// The browser suite is split over jobs, and each job runs two parts side by side. Nothing but the list of the jobs'
// names says that every part has one, and nothing but web/e2e/part.sh says which tests a part holds: with a part left
// out, or a test in no part's list, every job passes and a share of the tests runs nowhere. Each job's command is run
// here as CI runs it, through the Makefile and part.sh, over a made-up suite (see browserSuite).
func TestEveryPartOfTheBrowserSuiteHasAJob(t *testing.T) {
	root := repoRoot(t)
	j := workflows(t, root)[filepath.Join(".github", "workflows", "ci.yml")].Jobs["e2e-web"]
	names, _ := j.With["BROWSERS"].(string)
	command, _ := j.With["TEST_COMMAND"].(string)
	// The names part.sh deals the accessibility file by are the file's own: with another, the file would go whole to one part.
	for file, want := range map[string]string{"web/e2e/a11y.spec.ts": "test.describe('" + sharedViews + "'", "web/e2e/part.sh": " › " + sharedViews + " › "} {
		if !strings.Contains(readFile(t, root, file), want) {
			t.Errorf("%s holds no %q, the describe whose tests the parts deal out one at a time", file, want)
		}
	}

	ran := map[string]map[string][]string{} // the parts that ran a test, by browser and test
	parts := map[string][]string{}
	totals := map[string]int{}
	suite := newBrowserSuite(t, madeUpSuite())
	for _, name := range strings.Split(names, ",") {
		m := browserPart.FindStringSubmatch(name)
		if m == nil {
			t.Errorf("e2e-web's BROWSERS holds %q, want a browser and its part, such as chromium-2-of-5", name)
			continue
		}
		browser := m[1]
		part, _ := strconv.Atoi(m[2])
		total, _ := strconv.Atoi(m[3])
		if of, seen := totals[browser]; seen && of != total {
			t.Errorf("e2e-web splits %s in %d and in %d: the parts of two splits do not add up to the suite", browser, of, total)
		}
		totals[browser] = total
		parts[browser] = append(parts[browser], m[2])

		suite.forget(t)
		out, err := suite.job(t, command, name)
		if err != nil {
			t.Errorf("the command of %s fails: %v\n%s", name, err, out)
		}
		suite.expectOneBuild(t, name, browser)

		halves := []string{fmt.Sprintf("%s_%d_of_%d", browser, part, 2*total), fmt.Sprintf("%s_%d_of_%d", browser, part+total, 2*total)}
		got := suite.ran(t)
		if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, slices.Sorted(slices.Values(halves))) {
			t.Errorf("the job of %s runs the parts %v, want the two halves of its own, %v", name, keys, halves)
		}
		for half, tests := range got {
			// What a log in CI says of a part is what the next split is worked out from.
			if !strings.Contains(out, fmt.Sprintf("%d passed", len(tests))) || len(tests) > 0 && !strings.Contains(out, tests[0]) {
				t.Errorf("the job of %s does not show the %d tests that %s ran and how long they took:\n%s", name, len(tests), half, out)
			}
			for _, test := range tests {
				if ran[browser] == nil {
					ran[browser] = map[string][]string{}
				}
				ran[browser][test] = append(ran[browser][test], half)
			}
		}
	}

	if got := slices.Sorted(maps.Keys(parts)); !slices.Equal(got, []string{"chromium", "firefox", "webkit"}) {
		t.Errorf("e2e-web runs %v, want the three browsers the suite's configuration names", got)
	}
	for browser, got := range parts {
		want := make([]string, totals[browser])
		for i := range want {
			want[i] = strconv.Itoa(i + 1)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("e2e-web runs the parts %v of %s, want each of its %d once: the tests of a part with no job run nowhere", got, browser, totals[browser])
		}
		expectEachTestOnce(t, browser, 2*totals[browser], ran[browser]) // each job runs two halves of its own part
	}
}

// expectEachTestOnce holds what the parts of a browser ran to the suite: each test once and the teardown's in none, a
// file in one part alone, and the shared server's tests of the accessibility file spread evenly over the parts.
func expectEachTestOnce(t *testing.T, browser string, parts int, ran map[string][]string) {
	t.Helper()
	files := map[string]map[string]bool{}
	// Every part counts, one that holds none of them too.
	shared := map[string]int{}
	for i := range parts {
		shared[fmt.Sprintf("%s_%d_of_%d", browser, i+1, parts)] = 0
	}
	listed := 0
	for _, line := range madeUpSuite() {
		test := "  " + strings.ReplaceAll(line, "BROWSER", browser)
		if strings.Contains(line, "-zero]") {
			continue
		}
		listed++
		in := ran[test]
		if len(in) != 1 {
			t.Errorf("%s runs in the parts %v of %s, want in one", test, in, browser)
			continue
		}
		file, _, _ := strings.Cut(strings.SplitN(test, " › ", 2)[1], ":")
		if file == "a11y.spec.ts" && strings.Contains(test, " › "+sharedViews+" › ") {
			shared[in[0]]++
			continue
		}
		if files[file] == nil {
			files[file] = map[string]bool{}
		}
		files[file][in[0]] = true
	}
	if len(ran) != listed {
		t.Errorf("the parts of %s run %d tests, want the %d of its suite, and none of the teardown's", browser, len(ran), listed)
	}
	for file, in := range files {
		if len(in) != 1 {
			t.Errorf("%s is split over the parts %v of %s: a file goes whole to one part", file, slices.Sorted(maps.Keys(in)), browser)
		}
	}
	if counts := slices.Collect(maps.Values(shared)); slices.Max(counts)-slices.Min(counts) > 1 {
		t.Errorf("the parts of %s hold %v of the shared server's tests, want no part more than one over another", browser, shared)
	}
}

// A part that runs nothing and passes, or a job that passes with a half that failed, would look like a green run.
func TestAPartOfTheBrowserSuiteFailsRatherThanRunLess(t *testing.T) {
	// The made-up suite, and one test that no list can name: Playwright splits a list's line on ›.
	unlistable := append(madeUpSuite(), "[BROWSER] › a11y.spec.ts:2:1 › "+sharedViews+" › a split › title")
	for _, tc := range []struct {
		name  string
		part  string
		suite []string
		env   []string
		want  string
	}{
		{name: "a part with no test", part: "chromium-100-of-100", want: "no test for chromium-100-of-100"},
		{name: "a part past the total", part: "chromium-3-of-2", want: "usage:"},
		{name: "no part", part: "chromium", want: "usage:"},
		{name: "a list that fails", part: "chromium-1-of-2", env: []string{"FAIL_LIST=1"}},
		{name: "a list read as fewer tests than it names", part: "chromium-1-of-1", suite: unlistable, want: "cannot be listed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.suite == nil {
				tc.suite = madeUpSuite()
			}
			suite := newBrowserSuite(t, tc.suite)
			out, err := suite.run(t, append(tc.env, "QP_E2E_PART=direct"), "bash", "e2e/part.sh", tc.part)
			if err == nil || !strings.Contains(out, tc.want) {
				t.Errorf("part.sh %s ends with %v and says %q, want a failure that says %q", tc.part, err, out, tc.want)
			}
			if got := suite.ran(t); len(got) != 0 {
				t.Errorf("part.sh %s runs %v, want nothing run", tc.part, got)
			}
		})
	}
}

func TestABrowserJobFailsWhenAnyOfItsHalvesDoes(t *testing.T) {
	command, _ := workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "ci.yml")].Jobs["e2e-web"].With["TEST_COMMAND"].(string)

	for _, tc := range []struct {
		name   string
		env    []string
		halves []string // the parts that run to their end
	}{
		{name: "a part that fails", env: []string{"FAIL_PART=chromium_1_of_10"}, halves: []string{"chromium_6_of_10"}},
		{name: "an install that fails", env: []string{"FAIL_INSTALL=1"}},
		{name: "a build that fails", env: []string{"FAIL_BUILD=1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			suite := newBrowserSuite(t, madeUpSuite())
			out, err := suite.job(t, command, "chromium-1-of-5", tc.env...)
			if err == nil {
				t.Errorf("the job passes, want it to fail:\n%s", out)
			}
			done, err := filepath.Glob(filepath.Join(suite.results, "*.done"))
			if err != nil {
				t.Fatal(err)
			}
			for i := range done {
				done[i] = strings.TrimSuffix(filepath.Base(done[i]), ".done")
			}
			if !slices.Equal(done, tc.halves) {
				t.Errorf("the parts %v ran to their end, want %v:\n%s", done, tc.halves, out)
			}
			// Both outputs are read in the job's log: the failed part's and the other's.
			if len(tc.halves) > 0 && (!strings.Contains(out, "1 failed") || !strings.Contains(out, " passed (")) {
				t.Errorf("the job does not show both parts' output:\n%s", out)
			}
		})
	}
}

// Playwright accepts a leftover `.only` unless CI is set or it is told not to, and then runs that test alone of all a
// part holds: a part run on a laptop refuses one.
func TestAPartRefusesALeftoverOnly(t *testing.T) {
	s := newBrowserSuite(t, madeUpSuite())
	out, err := s.run(t, []string{"QP_E2E_PART=chromium_1_of_4"}, "bash", "e2e/part.sh", "chromium-1-of-4")
	if err != nil {
		t.Fatalf("the part fails: %v\n%s", err, out)
	}
	calls, err := os.ReadFile(s.calls)
	if err != nil {
		t.Fatal(err)
	}
	runs := slices.DeleteFunc(strings.Split(strings.TrimSpace(string(calls)), "\n"), func(call string) bool {
		return !strings.HasPrefix(call, "bunx playwright test ") || slices.Contains(strings.Fields(call), "--list")
	})
	if len(runs) != 1 || !slices.Contains(strings.Fields(runs[0]), "--forbid-only") {
		t.Errorf("the part runs %q, want one run, with --forbid-only", runs)
	}
}

// madeUpSuite is what the stand-in for Playwright lists, BROWSER standing for the project's name: a dozen files of one
// to five tests, one of which holds › in a title, the accessibility file's thirty tests of its shared server and its
// three others, and the teardown's one, which no list may hold. A title with quotes, brackets and a $ is among them.
func madeUpSuite() []string {
	lines := []string{"[BROWSER] › a11y.spec.ts:1:1 › the check of large letters sees a cut button"}
	for i := range 30 {
		lines = append(lines, fmt.Sprintf(`[BROWSER] › a11y.spec.ts:2:1 › %s › at 1280 px › finds nothing on view %d, it's [new], "quoted" and $so`, sharedViews, i))
	}
	lines = append(lines, "[BROWSER] › a11y.spec.ts:3:1 › the first run page › holds", "[BROWSER] › a11y.spec.ts:4:1 › the sign-in page › holds")
	for file := range 12 {
		for n := range 1 + file%5 {
			title := fmt.Sprintf("does thing %d (%d)", n, file)
			if file == 3 && n == 0 {
				title = "reads a › b"
			}
			lines = append(lines, fmt.Sprintf("[BROWSER] › f%02d.spec.ts:%d:1 › %s", file, n+1, title))
		}
	}
	return append(lines, "[BROWSER-zero] › zz-zero-reports.spec.ts:1:1 › counts no policy report")
}

// browserSuite is a copy of what a browser job runs, in a directory of its own: the Makefile and web/e2e/part.sh. Every
// tool they reach for is stood in for by a script that records what it is asked, so that no build, server or browser
// starts: bunx answers for Playwright, make runs for e2e-web-parts alone, and the rest do nothing.
type browserSuite struct {
	root, path, calls, results string
}

// bunxStandIn is Playwright as a job and part.sh reach it: it lists the suite, reads a list file as Playwright does (a
// line names a file, or one test by its titles, which a title holding "split › title" cannot be), and records what a
// run of one ran.
const bunxStandIn = `#!/bin/sh
printf 'bunx %s\n' "$*" >>"$CALLS"
if [ "$2" = install ]; then exit "${FAIL_INSTALL:-0}"; fi
browser= list= file=
for arg in "$@"; do
	case $arg in
	--project=*) browser=${arg#--project=} ;;
	--list) list=1 ;;
	--test-list=*) file=${arg#--test-list=} ;;
	esac
done
tests() { sed "s/BROWSER/$browser/g; s/^/  /" "$SUITE"; }
read_by_playwright() {
	tests | awk -v list="$file" '
		BEGIN { while ((getline line < list) > 0) { sub(/^ +/, "", line); want[line] = 1 } }
		{ test = $0; sub(/^ +/, "", test); path = test; sub(/:[0-9]+:[0-9]+ .*/, "", path) }
		(path in want) || ((test in want) && index(test, "split › title") == 0)'
}
if [ -n "$list" ]; then
	[ -z "$FAIL_LIST" ] || exit 1
	echo 'Listing tests:'
	if [ -n "$file" ]; then read_by_playwright; else tests; fi
	echo 'Total: some tests'
	exit 0
fi
read_by_playwright >"$RAN/$QP_E2E_PART"
if [ "$QP_E2E_PART" = "$FAIL_PART" ]; then echo '  1 failed'; exit 1; fi
# A part cut short as the other fails would be seen.
[ -z "$FAIL_PART" ] || sleep 1
cat "$RAN/$QP_E2E_PART"
printf '  %s passed (1.0s)\n' "$(grep -c . "$RAN/$QP_E2E_PART")"
: >"$RAN/$QP_E2E_PART.done"
`

func newBrowserSuite(t *testing.T, tests []string) browserSuite {
	t.Helper()
	root := repoRoot(t)
	dir := t.TempDir()
	s := browserSuite{root: filepath.Join(dir, "repo"), calls: filepath.Join(dir, "calls"), results: filepath.Join(dir, "ran")}
	bin := filepath.Join(dir, "bin")
	s.path = bin + string(os.PathListSeparator) + os.Getenv("PATH")

	makeBin, err := exec.LookPath("make")
	if err != nil {
		t.Fatal("make is not on the PATH: the job runs a target of the Makefile")
	}
	record := "#!/bin/sh\nprintf '%s %s\\n' \"${0##*/}\" \"$*\" >>\"$CALLS\"\n"
	files := map[string]string{
		filepath.Join(bin, "bunx"):    bunxStandIn,
		filepath.Join(bin, "timeout"): "#!/bin/sh\nshift 3\nexec \"$@\"\n", // macOS has none
		filepath.Join(bin, "make"):    record + "case \" $* \" in *' e2e-web-parts '*) exec " + makeBin + " \"$@\" ;; esac\nexit \"${FAIL_BUILD:-0}\"\n",
		filepath.Join(bin, "go"):      record,
		filepath.Join(bin, "bun"):     record,
		filepath.Join(bin, "docker"):  record,
		filepath.Join(dir, "suite"):   strings.Join(tests, "\n") + "\n",
	}
	for _, rel := range []string{"Makefile", "web/e2e/part.sh"} {
		files[filepath.Join(s.root, filepath.FromSlash(rel))] = readFile(t, root, rel)
	}
	for path, content := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(s.results, 0o700); err != nil {
		t.Fatal(err)
	}
	return s
}

// forget empties what the last run recorded. A suite is used again, rather than made again, since macOS takes a while
// to start a script it has not seen.
func (s browserSuite) forget(t *testing.T) {
	t.Helper()
	for _, path := range []string{s.calls, s.results} {
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(s.results, 0o700); err != nil {
		t.Fatal(err)
	}
}

// run runs a command in the copy's web/, as the catalogue runs a job's, with the stand-ins first on the PATH.
func (s browserSuite) run(t *testing.T, env []string, name string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = filepath.Join(s.root, "web")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(set string) bool {
		key, _, _ := strings.Cut(set, "=")
		return strings.HasPrefix(key, "MAKE") || strings.HasPrefix(key, "FAIL_") || strings.HasPrefix(key, "QP_E2E_") || key == "MFLAGS"
	})
	cmd.Env = append(cmd.Env, "PATH="+s.path, "CALLS="+s.calls, "RAN="+s.results,
		"SUITE="+filepath.Join(filepath.Dir(s.calls), "suite"), "CI=true")
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// job runs e2e-web's command as the catalogue does, through eval with the job's name in BROWSER.
func (s browserSuite) job(t *testing.T, command, name string, env ...string) (string, error) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal("bash is not on the PATH: the workflow's scripts run in it")
	}
	return s.run(t, append(env, "TEST_COMMAND="+command, "BROWSER="+name), bash, "--noprofile", "--norc", "-eo", "pipefail", "-c", `eval "$TEST_COMMAND"`)
}

// ran is what each part ran, by its name.
func (s browserSuite) ran(t *testing.T) map[string][]string {
	t.Helper()
	entries, err := os.ReadDir(s.results)
	if err != nil {
		t.Fatal(err)
	}
	ran := map[string][]string{}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".done") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.results, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		ran[entry.Name()] = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	}
	return ran
}

// expectOneBuild holds a job to one install of its browser and one build with its database, and to nothing else that
// builds or starts a thing: e2e-web-parts is run with none of the targets it would run first on a laptop.
func (s browserSuite) expectOneBuild(t *testing.T, name, browser string) {
	t.Helper()
	data, err := os.ReadFile(s.calls)
	if err != nil {
		t.Fatalf("the command of %s calls nothing: %v", name, err)
	}
	count := map[string]int{}
	for _, call := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		count[call]++
		if tool, _, _ := strings.Cut(call, " "); tool == "go" || tool == "bun" || tool == "docker" {
			t.Errorf("the job of %s runs %q: the build and the database are made once, by its own command", name, call)
		}
	}
	for _, want := range []string{"bunx playwright install --with-deps " + browser, "make -C .. build test-db-up"} {
		if count[want] != 1 {
			t.Errorf("the job of %s runs %q %d times, want once:\n%s", name, want, count[want], data)
		}
	}
}
