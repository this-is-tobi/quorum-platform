package repo

import (
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

// workflow is the part of a workflow file these tests read. Permissions and
// Needs are `any` because YAML lets each be written several ways, and an absent
// key must read differently from an empty one: no `permissions` at all is the
// repository's default, which is wider than any a workflow here wants.
type workflow struct {
	Permissions any            `yaml:"permissions"`
	Jobs        map[string]job `yaml:"jobs"`
}

type job struct {
	Uses  string         `yaml:"uses"`
	If    string         `yaml:"if"`
	Needs any            `yaml:"needs"`
	With  map[string]any `yaml:"with"`
	Steps []struct {
		Uses string `yaml:"uses"`
	} `yaml:"steps"`
}

func (j job) needs() []string {
	switch n := j.Needs.(type) {
	case string:
		return []string{n}
	case []any:
		var ids []string
		for _, id := range n {
			if s, ok := id.(string); ok {
				ids = append(ids, s)
			}
		}
		return ids
	}
	return nil
}

func workflows(t *testing.T, root string) map[string]workflow {
	t.Helper()
	var files []string
	for _, glob := range []string{"*.yml", "*.yaml"} {
		found, err := filepath.Glob(filepath.Join(root, ".github", "workflows", glob))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	if len(files) == 0 {
		t.Fatal("found no workflow under .github/workflows")
	}
	parsed := map[string]workflow{}
	for _, file := range files {
		rel, err := filepath.Rel(root, file)
		if err != nil {
			t.Fatal(err)
		}
		var w workflow
		if err := yaml.Unmarshal([]byte(readFile(t, root, filepath.ToSlash(rel))), &w); err != nil {
			t.Fatalf("%s is not a workflow this test can read: %v", rel, err)
		}
		parsed[rel] = w
	}
	return parsed
}

var (
	catalogUse = regexp.MustCompile(`^this-is-tobi/github-workflows/\.github/workflows/[a-z0-9-]+\.yml@v0$`)
	pinnedUse  = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*@[0-9a-f]{40}$`)
)

// allowedUse is the one rule for what a workflow may run: the owner's own
// catalogue at its moving v0 major, which is tested and released by the owner,
// or anything else pinned by the commit it was reviewed at. A tag can be moved
// by whoever owns the action; a commit cannot.
func allowedUse(uses string) bool {
	return catalogUse.MatchString(uses) || pinnedUse.MatchString(uses)
}

func TestEveryUseIsTheCatalogAtV0OrPinnedByCommit(t *testing.T) {
	sha := strings.Repeat("a1", 20)
	for _, tc := range []struct {
		uses string
		want bool
	}{
		{"this-is-tobi/github-workflows/.github/workflows/lint-go.yml@v0", true},
		{"actions/checkout@" + sha, true},
		{"owner/repo/sub/path@" + sha, true},
		{"this-is-tobi/github-workflows/.github/workflows/lint-go.yml@v1", false},
		{"this-is-tobi/github-workflows/.github/workflows/lint-go.yml@main", false},
		{"actions/checkout@v7", false},
		{"actions/checkout@" + sha[:39], false},
		{"actions/checkout@" + strings.ToUpper(sha), false},
		{"./.github/actions/local", false},
		{"docker://alpine@sha256:" + strings.Repeat("a", 64), false},
	} {
		if got := allowedUse(tc.uses); got != tc.want {
			t.Errorf("allowedUse(%q) = %v, want %v", tc.uses, got, tc.want)
		}
	}

	seen := 0
	for file, w := range workflows(t, repoRoot(t)) {
		for id, j := range w.Jobs {
			uses := []string{j.Uses}
			for _, s := range j.Steps {
				uses = append(uses, s.Uses)
			}
			for _, u := range uses {
				if u == "" {
					continue
				}
				seen++
				if !allowedUse(u) {
					t.Errorf("%s, job %s uses %q: use this-is-tobi/github-workflows at @v0, "+
						"or pin the action by its 40-character commit with the version in a comment", file, id, u)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("found no `uses:` in any workflow, which cannot be right")
	}
}

func TestNoWorkflowGrantsAnythingAtItsTop(t *testing.T) {
	for file, w := range workflows(t, repoRoot(t)) {
		if !atMostReadsContents(w.Permissions) {
			t.Errorf("%s has top-level permissions %v, want {} or contents: read: a job asks for "+
				"what it needs, and a workflow with no top-level block gets the repository's default", file, w.Permissions)
		}
	}
}

// atMostReadsContents is true for `{}` and for `contents: read`, and false for
// an absent block, a shorthand such as read-all or write-all, and anything
// wider.
func atMostReadsContents(permissions any) bool {
	granted, ok := permissions.(map[string]any)
	if !ok {
		return false
	}
	for scope, level := range granted {
		if scope != "contents" || level != "read" {
			return false
		}
	}
	return true
}

func TestTheAggregateCheckNeedsEveryOtherJob(t *testing.T) {
	ci := workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "ci.yml")]
	aggregate, ok := ci.Jobs["all-jobs-passed"]
	if !ok {
		t.Fatal("ci.yml has no all-jobs-passed job, the one check a ruleset requires")
	}

	var others []string
	for id := range ci.Jobs {
		if id != "all-jobs-passed" {
			others = append(others, id)
		}
	}
	got := aggregate.needs()
	sort.Strings(others)
	sort.Strings(got)
	if !slices.Equal(got, others) {
		t.Errorf("all-jobs-passed needs %v, want every other job of ci.yml, %v: a job left out can "+
			"fail on its own and reach the check as a skip", got, others)
	}

	if !strings.Contains(aggregate.If, "always()") {
		t.Errorf("all-jobs-passed runs `if: %s`, want always(): the check must report when a job upstream failed", aggregate.If)
	}
	if aggregate.With["NEEDS"] != "${{ toJson(needs) }}" {
		t.Errorf("all-jobs-passed passes NEEDS %q, want its own needs context, ${{ toJson(needs) }}", aggregate.With["NEEDS"])
	}
}

// TestEveryPublishingJobWaitsForTheReleaseCheck holds cd.yml to the two checks
// that make a release come from the commit it tags. release-please releases any
// merged release pull request still waiting, tagging that pull request's merge
// commit, whatever commit the run is on, and a queued run is replaced by a newer
// one. So release needs the guard, which fails while another commit waits to be
// released, and every job that builds or publishes needs the check, which fails
// when the commit release-please tagged is not this run's.
func TestEveryPublishingJobWaitsForTheReleaseCheck(t *testing.T) {
	cd := workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "cd.yml")]
	for _, id := range []string{"release-guard", "release", "release-check"} {
		if _, ok := cd.Jobs[id]; !ok {
			t.Fatalf("cd.yml has no %s job: a release must come from the commit it tags, or not at all", id)
		}
	}
	if !slices.Contains(cd.Jobs["release"].needs(), "release-guard") {
		t.Errorf("release needs %v, want release-guard among them: release-please would otherwise release "+
			"another commit's release pull request from this run", cd.Jobs["release"].needs())
	}
	if !slices.Contains(cd.Jobs["release-check"].needs(), "release") {
		t.Errorf("release-check needs %v, want release among them: it reads the commit release-please tagged",
			cd.Jobs["release-check"].needs())
	}

	reaches := func(id string) bool {
		seen := map[string]bool{}
		var walk func(string) bool
		walk = func(at string) bool {
			if at == "release-check" {
				return true
			}
			if seen[at] {
				return false
			}
			seen[at] = true
			for _, next := range cd.Jobs[at].needs() {
				if walk(next) {
					return true
				}
			}
			return false
		}
		return walk(id)
	}
	for id := range cd.Jobs {
		switch id {
		case "release-guard", "release", "release-check":
			continue
		}
		if !reaches(id) {
			t.Errorf("cd.yml job %s does not wait for release-check, through its needs or theirs: it would build "+
				"or publish from a commit the release may not be tagged on", id)
		}
	}
}

// webJobs are the jobs of ci.yml that run the web app: the catalogue's JavaScript
// workflows take the Bun to run from RUNTIME_VERSION, and with none they run the
// latest, which is no release anything here pins.
var webJobs = []string{"lint-web", "test-web", "e2e-web"}

func TestEveryWebJobRunsTheBunThePinsName(t *testing.T) {
	root := repoRoot(t)
	ci := workflows(t, root)[filepath.Join(".github", "workflows", "ci.yml")]
	want := bunPins[0].read.FindStringSubmatch(readFile(t, root, bunPins[0].file))[1]

	for _, id := range webJobs {
		j, ok := ci.Jobs[id]
		if !ok {
			t.Errorf("ci.yml has no job %s", id)
			continue
		}
		if got := j.With["RUNTIME_VERSION"]; got != want {
			t.Errorf("%s passes RUNTIME_VERSION %v, want %s, the Bun mise.toml pins: with none the job runs the latest", id, got, want)
		}
		if got := j.With["WORKING_DIRECTORY"]; got != "web" {
			t.Errorf("%s runs in %v, want web", id, got)
		}
	}
}

// ci.yml does not run `make generate-check`, which needs Go and Bun both, so two
// jobs hold one half each: the test job the half Go can, the queries sqlc
// generates (TestTestFailsOnGeneratedQueriesThatDrifted), and the web app's own
// job the half Bun can: the types it generates from api/openapi.json must be the
// ones committed.
func TestTestWebFailsOnGeneratedTypesThatDrifted(t *testing.T) {
	ci := workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "ci.yml")]

	pre, _ := ci.Jobs["test-web"].With["TEST_PRECOMMAND"].(string)

	for _, step := range []string{"bun run generate", "git diff --exit-code src/types/api.d.ts", "bun run compile", "bun run knip"} {
		if !strings.Contains(pre, step) {
			t.Errorf("test-web's TEST_PRECOMMAND is %q, want it to run %q", pre, step)
		}
	}
	if strings.Index(pre, "bun run generate") > strings.Index(pre, "git diff --exit-code") {
		t.Errorf("test-web's TEST_PRECOMMAND is %q, want the types generated before they are compared", pre)
	}
}

// The queries' Go is generated from the SQL, and a change to a query that leaves
// internal/store/db as it was compiles and passes every test written before it.
// sqlc needs Go alone, so the job that has Go runs the check before the suite,
// through the Makefile target `make generate-check` runs too.
func TestTestFailsOnGeneratedQueriesThatDrifted(t *testing.T) {
	root := repoRoot(t)
	ci := workflows(t, root)[filepath.Join(".github", "workflows", "ci.yml")]

	pre, _ := ci.Jobs["test"].With["TEST_PRECOMMAND"].(string)

	if !strings.Contains(pre, "make sqlc-check") {
		t.Errorf("test's TEST_PRECOMMAND is %q, want it to run `make sqlc-check`: nothing else in ci.yml compares internal/store/db with the SQL", pre)
	}

	makefile := readFile(t, root, "Makefile")
	recipe := regexp.MustCompile(`(?m)^sqlc-check:.*\n((?:\t.*\n)+)`).FindStringSubmatch(makefile)
	if recipe == nil || !strings.Contains(recipe[1], "$(SQLC) diff") {
		t.Errorf("the Makefile's sqlc-check target does not run `$(SQLC) diff`, which is the whole of what it is for")
	}
	if generate := regexp.MustCompile(`(?m)^generate-check:([^#\n]*)`).FindStringSubmatch(makefile); generate == nil ||
		!strings.Contains(" "+generate[1]+" ", " sqlc-check ") {
		t.Errorf("the Makefile's generate-check does not depend on sqlc-check, so the local check and CI's would say different things")
	}
}
