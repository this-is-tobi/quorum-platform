package exports_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The configuration quorum checks the cases with. Its model does not exist and its address answers nothing: a dry run calls neither.
const benchConfig = `providers:
  local:
    protocol: openai-compatible
    baseUrl: http://127.0.0.1:9/v1
    model: made-up
    contextTokens: 128000
profiles:
  code-review: {}
`

// The schema and the rules a test can copy from quorum say that a file of cases is well formed. That quorum reads it, and finds in a
// clone the code each case is about, is quorum's to say: this has a released quorum read the file, of a review of a change and of one
// of files. `make exports-check` fetches the binary, checks who built it and runs this test, which every other run of the suite skips.
func TestQuorumReadsTheCasesOfAProject(t *testing.T) {
	quorum := os.Getenv("QUORUM_BIN")
	if quorum == "" {
		t.Skip("QUORUM_BIN names no quorum: make exports-check fetches one and runs this test")
	}
	dir := t.TempDir()
	clone := filepath.Join(dir, "clones", "github.com", "example", "project")
	first := commit(t, clone, map[string]string{"src/a.ts": lines("before"), "src/f.ts": lines("before"), "src/caller.ts": lines("before")})
	// quorum refuses a claim about a line that the change leaves as it was.
	second := commit(t, clone, map[string]string{"src/a.ts": lines("after")})

	e, _ := newBench(t)
	e.send(e.result(func(doc map[string]any) {
		doc["meta"].(map[string]any)["source"] = map[string]any{"kind": "range", "base": first, "mergeBase": first, "head": second, "objectFormat": "sha1"}
	}, at("a", "high")))
	e.send(e.result(ofPaths(second, "src/f.ts"), at("f", "high")))
	e.decide("a", `{"axis":"judgement","value":"false","reason":"checked-elsewhere","locations":["src/caller.ts:3-4"]}`)
	e.decide("f", `{"axis":"judgement","value":"true"}`)
	cases, content := e.cases(tune)
	if len(cases.Cases) != 2 {
		t.Fatalf("the file holds %q, want the case of each run", cases.ids())
	}

	write(t, filepath.Join(dir, "alpha-tune", "suite.yaml"), string(content))
	write(t, filepath.Join(dir, "bench.yaml"), benchConfig)
	cmd := exec.CommandContext(t.Context(), quorum, "bench", "--dry-run", "--clones", "clones", "-c", "bench.yaml", "alpha-tune")
	cmd.Dir = dir
	// Nothing of whoever runs the test: neither their configuration, nor their keys, nor the token the binary was fetched with.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()}
	out, err := cmd.CombinedOutput()
	// A dry run whose clones lack a commit exits 0 as well, so the exit alone would say nothing.
	if err != nil || !strings.Contains(string(out), "2 of 2 cases ready") {
		t.Errorf("quorum bench --dry-run: %v, want exit 0 and 2 of 2 cases ready\n%s\nthe file:\n%s", err, out, content)
	}
}

// lines is a file long enough for the fixture's line 42.
func lines(word string) string { return strings.Repeat("// "+word+"\n", 60) }

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// commit writes the files in a repository, which it makes when there is none, and is the commit that holds them.
func commit(t *testing.T, repo string, files map[string]string) string {
	t.Helper()
	for name, content := range files {
		write(t, filepath.Join(repo, name), content)
	}
	git := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo, "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
		// No configuration of the machine's: it may sign commits, or run hooks.
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "--quiet")
	git("add", ".")
	git("commit", "--quiet", "--message", "a commit")
	return git("rev-parse", "HEAD")
}
