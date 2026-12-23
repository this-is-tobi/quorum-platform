package repo

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

// workflow is the part of a workflow file these tests read. Permissions and
// Needs are `any` because YAML lets each be written several ways, and an absent
// key must read differently from an empty one: no `permissions` at all is the
// repository's default, which is wider than any a workflow here wants.
type workflow struct {
	On          any            `yaml:"on"`
	Permissions any            `yaml:"permissions"`
	Concurrency map[string]any `yaml:"concurrency"`
	Jobs        map[string]job `yaml:"jobs"`
}

type job struct {
	Name           string         `yaml:"name"`
	Uses           string         `yaml:"uses"`
	If             string         `yaml:"if"`
	Needs          any            `yaml:"needs"`
	Permissions    any            `yaml:"permissions"`
	Env            map[string]any `yaml:"env"`
	TimeoutMinutes int            `yaml:"timeout-minutes"`
	With           map[string]any `yaml:"with"`
	Secrets        map[string]any `yaml:"secrets"`
	Steps          []step         `yaml:"steps"`
}

type step struct {
	Name            string         `yaml:"name"`
	ID              string         `yaml:"id"`
	If              string         `yaml:"if"`
	Uses            string         `yaml:"uses"`
	With            map[string]any `yaml:"with"`
	Env             map[string]any `yaml:"env"`
	Run             string         `yaml:"run"`
	ContinueOnError any            `yaml:"continue-on-error"`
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

// browserPart is one name of e2e-web's BROWSERS, a browser and the part of its tests a job runs: chromium-2-of-5.
var browserPart = regexp.MustCompile(`^([a-z]+)-([1-9][0-9]*)-of-([1-9][0-9]*)$`)

// The browser suite is split over jobs, and nothing but the list of their names says that every part has one: with a part
// left out, every job passes and a share of the tests runs nowhere. The command each job runs is run here for its name,
// with a bunx that records its calls, so that a name the command misreads fails on the part it asks Playwright for.
func TestEveryPartOfTheBrowserSuiteHasAJob(t *testing.T) {
	j := workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "ci.yml")].Jobs["e2e-web"]
	names, _ := j.With["BROWSERS"].(string)
	command, _ := j.With["TEST_COMMAND"].(string)

	parts := map[string][]string{}
	totals := map[string]string{}
	for _, name := range strings.Split(names, ",") {
		m := browserPart.FindStringSubmatch(name)
		if m == nil {
			t.Errorf("e2e-web's BROWSERS holds %q, want a browser and its part, such as chromium-2-of-5", name)
			continue
		}
		browser, part, total := m[1], m[2], m[3]
		if of, seen := totals[browser]; seen && of != total {
			t.Errorf("e2e-web splits %s in %s and in %s: the parts of two splits do not add up to the suite", browser, of, total)
		}
		totals[browser] = total
		parts[browser] = append(parts[browser], part)

		calls := runTheBrowserCommand(t, command, name)
		want := []string{
			"playwright install --with-deps " + browser,
			"playwright test --project=" + browser + " --shard=" + part + "/" + total,
		}
		if !slices.Equal(calls, want) {
			t.Errorf("the job of %s runs %q, want %q", name, calls, want)
		}
	}

	if got := slices.Sorted(maps.Keys(parts)); !slices.Equal(got, []string{"chromium", "firefox", "webkit"}) {
		t.Errorf("e2e-web runs %v, want the three browsers the suite's configuration names", got)
	}
	for browser, got := range parts {
		total, _ := strconv.Atoi(totals[browser])
		want := make([]string, total)
		for i := range want {
			want[i] = strconv.Itoa(i + 1)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("e2e-web runs the parts %v of %s, want each of its %d once: the tests of a part with no job run nowhere", got, browser, total)
		}
	}
}

// runTheBrowserCommand runs e2e-web's command as the catalogue does, through eval with the job's name in BROWSER, and
// returns the calls of bunx. The timeout it finds first runs what it is given: macOS has none.
func runTheBrowserCommand(t *testing.T, command, name string) []string {
	t.Helper()

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal("bash is not on the PATH: the workflow's scripts run in it")
	}
	bin := t.TempDir()
	record := filepath.Join(bin, "calls")
	for tool, script := range map[string]string{
		"bunx":    "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$CALLS\"\n",
		"timeout": "#!/bin/sh\nshift 3\nexec \"$@\"\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, tool), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), bash, "--noprofile", "--norc", "-eo", "pipefail", "-c", `eval "$TEST_COMMAND"`)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TEST_COMMAND="+command, "BROWSER="+name, "CALLS="+record)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("the command of %s fails: %v\n%s", name, err, out)
	}
	data, err := os.ReadFile(record)
	if err != nil {
		t.Errorf("the command of %s calls no bunx: %v", name, err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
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

// cdJob is a job of cd.yml.
func cdJob(t *testing.T, id string) job {
	t.Helper()
	j, ok := workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "cd.yml")].Jobs[id]
	if !ok {
		t.Fatalf("cd.yml has no job %s", id)
	}
	return j
}

const (
	releaseGo     = "this-is-tobi/github-workflows/.github/workflows/release-go.yml@v0"
	publicGate    = "github.event.repository.visibility == 'public'"
	releasedGate  = "needs.release.outputs.release-created == 'true'"
	buildDocker   = "this-is-tobi/github-workflows/.github/workflows/build-docker.yml@v0"
	attestDocker  = "this-is-tobi/github-workflows/.github/workflows/attest-docker.yml@v0"
	attestGo      = "this-is-tobi/github-workflows/.github/workflows/attest-go.yml@v0"
	runnerImage   = "ghcr.io/this-is-tobi/quorum-platform-runner"
	goreleaserCfg = ".goreleaser.yaml"
)

// permissionsOf reads a job's `permissions:` as scope and level, and fails the test on any other shape.
func permissionsOf(t *testing.T, id string, j job) map[string]string {
	t.Helper()
	granted, ok := j.Permissions.(map[string]any)
	if !ok {
		t.Fatalf("%s has permissions %v, want a block of scopes", id, j.Permissions)
	}
	read := map[string]string{}
	for scope, level := range granted {
		read[scope], _ = level.(string)
	}
	return read
}

// The release attaches quorum-runner's archives and checksums to the GitHub release release-please made,
// private or public: nothing a binary asks for is a public repository's. The job calls the catalogue's
// release-go, whose own job declares `packages: write` for the configurations that push images, and
// GitHub refuses to start a workflow whose called job asks for more than its caller grants: a caller of
// `contents: write` alone stops cd.yml before any job runs, release-please's among them. It waits for the
// release check like every job that builds, since the tag it builds from is only this run's when the
// check says so.
func TestTheReleaseAttachesTheRunnersBinaries(t *testing.T) {
	binaries := cdJob(t, "binaries")

	if binaries.Uses != releaseGo {
		t.Errorf("binaries uses %q, want %s", binaries.Uses, releaseGo)
	}
	if got := binaries.With["CONFIG"]; got != goreleaserCfg {
		t.Errorf("binaries passes CONFIG %v, want %s", got, goreleaserCfg)
	}
	if _, err := os.Stat(filepath.Join(repoRoot(t), goreleaserCfg)); err != nil {
		t.Errorf("binaries names %s: %v", goreleaserCfg, err)
	}

	needs := binaries.needs()
	slices.Sort(needs)
	if !slices.Equal(needs, []string{"release", "release-check"}) {
		t.Errorf("binaries needs %v, want release and release-check: it builds the release's tag, and only when the check says the tag is this run's", needs)
	}
	if want := "${{ " + releasedGate + " }}"; binaries.If != want {
		t.Errorf("binaries runs `if: %s`, want `if: %s`", binaries.If, want)
	}
	if strings.Contains(binaries.If, "visibility") {
		t.Errorf("binaries runs `if: %s`, want no visibility gate: a private release carries its binaries, the way a person admitted to the repository gets one", binaries.If)
	}

	if got := permissionsOf(t, "binaries", binaries); !maps.Equal(got, map[string]string{"contents": "write", "packages": "write"}) {
		t.Errorf("binaries has permissions %v, want contents: write and packages: write: release-go's job declares packages: write, "+
			"and GitHub refuses to start a workflow whose called job asks for more than its caller grants", got)
	}
	for _, name := range []string{"APP_CLIENT_ID", "APP_PRIVATE_KEY"} {
		if got, want := binaries.Secrets[name], "${{ secrets."+name+" }}"; got != want {
			t.Errorf("binaries passes secret %s as %v, want %s, as release does", name, got, want)
		}
	}
}

// The image and the attestations are what a private repository cannot publish: the signature writes the
// repository's name and commits to Sigstore's public transparency log, GitHub's artifact attestations
// need GitHub Enterprise Cloud there, and the public registry takes no image of a private release. So
// each carries the gate, the way docker does, and does not lean on the job it needs being skipped.
func TestTheRunnersImageAndAttestationsWaitForAPublicRepository(t *testing.T) {
	for _, id := range []string{"docker", "docker-runner", "attest-docker-runner", "attest-binaries"} {
		if got := cdJob(t, id).If; !strings.Contains(got, publicGate) {
			t.Errorf("%s runs `if: %s`, want it to carry %s", id, got, publicGate)
		}
	}

	image := cdJob(t, "docker-runner")
	if image.Uses != buildDocker {
		t.Errorf("docker-runner uses %q, want %s", image.Uses, buildDocker)
	}
	if !strings.Contains(image.If, releasedGate) {
		t.Errorf("docker-runner runs `if: %s`, want it to carry %s", image.If, releasedGate)
	}
	needs := image.needs()
	slices.Sort(needs)
	if !slices.Equal(needs, []string{"release", "release-check"}) {
		t.Errorf("docker-runner needs %v, want release and release-check, as docker does", needs)
	}
	for input, want := range map[string]any{
		"IMAGE_NAME":          runnerImage,
		"IMAGE_TARGET":        "quorum-runner",
		"IMAGE_DOCKERFILE":    "./Dockerfile",
		"IMAGE_CONTEXT":       "./",
		"IMAGE_TAG":           "${{ needs.release.outputs.version }}",
		"LATEST_TAG":          true,
		"TAG_MAJOR_AND_MINOR": true,
	} {
		if got := image.With[input]; got != want {
			t.Errorf("docker-runner passes %s %v, want %v", input, got, want)
		}
	}
	if args, _ := image.With["BUILD_ARGS"].(string); !strings.Contains(args, "VERSION=${{ needs.release.outputs.version }}") || !strings.Contains(args, "COMMIT=${{ github.sha }}") {
		t.Errorf("docker-runner passes BUILD_ARGS %q, want VERSION and COMMIT, which `quorum-runner version` prints", args)
	}
	if got := image.With["PUSH"]; got != nil && got != true {
		t.Errorf("docker-runner passes PUSH %v, want it left on: a release publishes the image", got)
	}

	imageAttestation := cdJob(t, "attest-docker-runner")
	if imageAttestation.Uses != attestDocker {
		t.Errorf("attest-docker-runner uses %q, want %s", imageAttestation.Uses, attestDocker)
	}
	if !slices.Equal(imageAttestation.needs(), []string{"docker-runner"}) {
		t.Errorf("attest-docker-runner needs %v, want docker-runner alone: the digest it signs is that job's", imageAttestation.needs())
	}
	for input, want := range map[string]any{
		"IMAGE_NAME": "${{ needs.docker-runner.outputs.image }}",
		"DIGEST":     "${{ needs.docker-runner.outputs.digest }}",
		"PROVENANCE": true,
		"SBOM":       true,
		"SIGN":       true,
	} {
		if got := imageAttestation.With[input]; got != want {
			t.Errorf("attest-docker-runner passes %s %v, want %v", input, got, want)
		}
	}
	wantImagePermissions := map[string]string{"packages": "write", "id-token": "write", "attestations": "write"}
	if got := permissionsOf(t, "attest-docker-runner", imageAttestation); !maps.Equal(got, wantImagePermissions) {
		t.Errorf("attest-docker-runner has permissions %v, want %v", got, wantImagePermissions)
	}

	binariesAttestation := cdJob(t, "attest-binaries")
	if binariesAttestation.Uses != attestGo {
		t.Errorf("attest-binaries uses %q, want %s", binariesAttestation.Uses, attestGo)
	}
	needs = binariesAttestation.needs()
	slices.Sort(needs)
	if !slices.Equal(needs, []string{"binaries", "release"}) {
		t.Errorf("attest-binaries needs %v, want release and binaries: it attests the assets that job attached", needs)
	}
	if got := binariesAttestation.With["TAG"]; got != "${{ needs.release.outputs.tag-name }}" {
		t.Errorf("attest-binaries passes TAG %v, want the tag release-please made", got)
	}
	if binariesAttestation.With["PROVENANCE"] != true || binariesAttestation.With["SIGN"] != true {
		t.Errorf("attest-binaries passes PROVENANCE %v and SIGN %v, want both on", binariesAttestation.With["PROVENANCE"], binariesAttestation.With["SIGN"])
	}
	wantBinariesPermissions := map[string]string{"contents": "write", "id-token": "write", "attestations": "write"}
	if got := permissionsOf(t, "attest-binaries", binariesAttestation); !maps.Equal(got, wantBinariesPermissions) {
		t.Errorf("attest-binaries has permissions %v, want %v", got, wantBinariesPermissions)
	}
}

// A pull request builds the image a release would publish, for both architectures it ships and each on
// its native runner, and publishes nothing: the arm64 leg would otherwise run for the first time on
// release day.
func TestCIBuildsTheRunnersImageUnpushed(t *testing.T) {
	build := ciJob(t, "build-runner")

	if build.Uses != buildDocker {
		t.Errorf("build-runner uses %q, want %s", build.Uses, buildDocker)
	}
	for input, want := range map[string]any{
		"IMAGE_NAME":       runnerImage,
		"IMAGE_TARGET":     "quorum-runner",
		"IMAGE_DOCKERFILE": "./Dockerfile",
		"IMAGE_CONTEXT":    "./",
		"PUSH":             false,
		"BUILD_AMD64":      true,
		"BUILD_ARM64":      true,
	} {
		if got := build.With[input]; got != want {
			t.Errorf("build-runner passes %s %v, want %v", input, got, want)
		}
	}
	if !slices.Equal(build.needs(), []string{"changes"}) || build.If != "${{ needs.changes.outputs.code == 'true' }}" {
		t.Errorf("build-runner needs %v and runs `if: %s`, want the changes job and the code alone: the chart does not install it", build.needs(), build.If)
	}
	wantPermissions := map[string]string{"packages": "write", "contents": "read"}
	if got := permissionsOf(t, "build-runner", build); !maps.Equal(got, wantPermissions) {
		t.Errorf("build-runner has permissions %v, want %v: build-docker's job declares packages: write, and nothing is pushed", got, wantPermissions)
	}
}

const (
	quorumRepository = "this-is-tobi/quorum"
	vendoringBranch  = `chore/vendor-quorum-${VERSION}`
	vendoringMessage = `feat: read quorum ${VERSION}'s results`
	runsHere         = "steps.%s.outputs.proceed == 'true'"
)

// vendoring is vendor-quorum.yml and its one job.
func vendoring(t *testing.T) (workflow, job) {
	t.Helper()
	w, ok := workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "vendor-quorum.yml")]
	if !ok {
		t.Fatal("there is no .github/workflows/vendor-quorum.yml: a new quorum release is vendored by a person, " +
			"each time, or not at all")
	}
	if len(w.Jobs) != 1 {
		t.Fatalf("vendor-quorum.yml has %d jobs, want one: it holds the write token, and each job asks for its own", len(w.Jobs))
	}
	for _, j := range w.Jobs {
		return w, j
	}
	panic("unreachable")
}

// stepRunning is the index of the first step whose script holds the text, or -1.
func stepRunning(j job, text string) int {
	return slices.IndexFunc(j.Steps, func(s step) bool { return strings.Contains(s.Run, text) })
}

// stepUsing is the index of the first step that uses the action, whatever commit it is pinned at, or -1.
func stepUsing(j job, action string) int {
	return slices.IndexFunc(j.Steps, func(s step) bool { return strings.HasPrefix(s.Uses, action+"@") })
}

// The workflow opens a pull request that a person reviews, never one that merges: it runs on Monday at 06:00 UTC
// and when someone asks, holds nothing but what its one job asks for, and runs what it needs in the order that
// keeps a file nobody has verified out of any commit. A job that stops, because the release is vendored already,
// stops the steps after it without failing, so that the next week's run is no red run.
func TestTheVendoringWorkflowRunsWeeklyWithNoMoreThanItNeeds(t *testing.T) {
	w, j := vendoring(t)

	on, _ := w.On.(map[string]any)
	if got := slices.Sorted(maps.Keys(on)); !slices.Equal(got, []string{"schedule", "workflow_dispatch"}) {
		t.Errorf("vendor-quorum.yml runs on %v, want schedule and workflow_dispatch alone: a trigger an outsider can start "+
			"would run a job that holds the write token", got)
	}
	schedule, _ := on["schedule"].([]any)
	if len(schedule) != 1 {
		t.Fatalf("vendor-quorum.yml has %d schedules, want one", len(schedule))
	}
	if got, _ := schedule[0].(map[string]any)["cron"].(string); got != "0 6 * * 1" {
		t.Errorf("vendor-quorum.yml is scheduled at %q, want %q: Monday at 06:00 UTC", got, "0 6 * * 1")
	}

	if granted, ok := w.Permissions.(map[string]any); !ok || len(granted) != 0 {
		t.Errorf("vendor-quorum.yml has top-level permissions %v, want {}: the job asks for what it needs", w.Permissions)
	}
	if want := "github.ref == format('refs/heads/{0}', github.event.repository.default_branch)"; j.If != want {
		t.Errorf("the job runs `if: %s`, want `if: %s`: a workflow_dispatch started on another branch would vendor on top of "+
			"it and open a pull request carrying its commits", j.If, want)
	}
	if group, _ := w.Concurrency["group"].(string); group == "" || w.Concurrency["cancel-in-progress"] != false {
		t.Errorf("vendor-quorum.yml has concurrency %v, want one group that never cancels a run in progress: "+
			"a run cancelled between its push and its pull request leaves the branch that stops the next ones", w.Concurrency)
	}
	wantPermissions := map[string]string{"contents": "write", "pull-requests": "write", "attestations": "read"}
	if got := permissionsOf(t, "the job", j); !maps.Equal(got, wantPermissions) {
		t.Errorf("the job has permissions %v, want %v: contents and pull-requests for the fallback token, "+
			"attestations for gh's verification of each file", got, wantPermissions)
	}

	for _, s := range j.Steps {
		if s.Uses != "" && !allowedUse(s.Uses) {
			t.Errorf("step %q uses %q: use this-is-tobi/github-workflows at @v0, or pin the action by its "+
				"40-character commit with the version in a comment", s.Name, s.Uses)
		}
	}

	// The order is the safety: nothing is committed before every file of the release has its attestation verified.
	last := -1
	for _, command := range []string{
		"gh release view --repo " + quorumRepository,
		"make vendor-quorum VERSION=",
		"gh attestation verify",
		"make generate",
		"git -c core.hooksPath=/dev/null commit",
		"git -c core.hooksPath=/dev/null push",
		"gh pr create",
	} {
		at := stepRunning(j, command)
		switch {
		case at < 0:
			t.Errorf("no step runs %q", command)
		case at < last:
			t.Errorf("%q runs in step %d, before the step %d that must precede it", command, at, last)
		default:
			last = at
		}
	}
	for _, s := range j.Steps {
		for _, line := range strings.Split(s.Run, "\n") {
			if strings.Contains(line, "gh attestation verify") && !strings.Contains(line, "--repo "+quorumRepository) {
				t.Errorf("step %q runs `%s`, want it to verify against --repo %s: an attestation of another repository's "+
					"build says nothing of quorum's", s.Name, strings.TrimSpace(line), quorumRepository)
			}
		}
	}
	checkTheAttestationFailsTheJob(t, j)

	// Stopping is a step's output and every step after it asks for it: no step can leave the job, and a failed job
	// would turn each week's run after the release is vendored red.
	deciding := stepRunning(j, "proceed=false")
	if deciding < 0 {
		t.Fatal("no step stops the job when the platform reads the release already: it would be vendored again every week")
	}
	decider := j.Steps[deciding]
	checkWhatTheJobVendors(t, decider)
	for at, s := range j.Steps[deciding+1:] {
		if !strings.Contains(s.If, fmt.Sprintf(runsHere, decider.ID)) {
			t.Errorf("step %q (%d after %q) runs `if: %s`, want it to carry %s: it would run on a release already vendored",
				s.Name, at+1, decider.Name, s.If, fmt.Sprintf(runsHere, decider.ID))
		}
	}

	checkTheAppTokenAndItsFallback(t, j, decider)
}

// checkWhatTheJobVendors runs the script of the step that decides, on a platform that holds 0.9.0, 0.21.0 and 0.21.1. The job
// vendors a release of a minor the platform holds none of, and stops without failing for any other: the platform reads a
// later patch with the files of the patch before it, so a pull request for each would hold nothing it needs.
func checkWhatTheJobVendors(t *testing.T, decider step) {
	t.Helper()

	for _, tc := range []struct {
		name, version, branch, want string
	}{
		{"a release held", "0.21.1", "", "proceed=false"},
		{"a later patch of a release held", "0.21.2", "", "proceed=false"},
		{"a later patch with more digits", "0.21.10", "", "proceed=false"},
		{"a newer minor", "0.22.0", "", "proceed=true"},
		{"a newer minor whose first release was missed", "0.22.3", "", "proceed=true"},
		{"a newer major of the same minor", "1.21.0", "", "proceed=true"},
		{"a minor whose digits start those of one held", "0.2.0", "", "proceed=true"},
		{"a newer minor proposed already", "0.22.0", "0.22.0", "proceed=false"},
		{"a newer minor beside another's branch", "0.22.0", "0.22.0-old", "proceed=true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, code, out := runTheDecidingScript(t, decider.Run, tc.version, tc.branch)
			if code != 0 || got != tc.want {
				t.Errorf("for quorum %s, step %q exits %d and writes %q, want 0 and %q:\n%s", tc.version, decider.Name, code, got, tc.want, out)
			}
		})
	}
}

// runTheDecidingScript runs the script as the runner runs a step with no shell named (bash -e), in a directory that holds
// three releases, with a gh that lists the vendoring branch of the version named, if one is. It returns what the script
// writes to GITHUB_OUTPUT, and the exit code.
func runTheDecidingScript(t *testing.T, script, version, branch string) (written string, code int, out string) {
	t.Helper()

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal("bash is not on the PATH: the workflow's scripts run in it")
	}
	root, bin := t.TempDir(), t.TempDir()
	for _, held := range []string{"0.9.0", "0.21.0", "0.21.1"} {
		if err := os.MkdirAll(filepath.Join(root, "internal", "contracts", "quorum", held), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gh := "#!/bin/sh\nif [ -n \"$BRANCH\" ]; then echo \"refs/heads/chore/vendor-quorum-$BRANCH\"; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o700); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(bin, "output")

	cmd := exec.CommandContext(t.Context(), bash, "-e", "-c", script)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"VERSION="+version, "BRANCH="+branch, "GITHUB_REPOSITORY=example/platform", "GITHUB_OUTPUT="+output)
	combined, runErr := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case errors.As(runErr, &exit):
		code = exit.ExitCode()
	case runErr != nil:
		t.Fatalf("the script did not run: %v", runErr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Errorf("the script writes nothing to GITHUB_OUTPUT: %v", err)
	}
	return strings.TrimSpace(string(data)), code, string(combined)
}

// checkTheAppTokenAndItsFallback holds the token of the push and of the pull request: the App's, minted once the
// commit exists, and GITHUB_TOKEN's when the repository holds no App. The pull request of the App's token runs
// its checks as any other, which one of GITHUB_TOKEN's does not.
func checkTheAppTokenAndItsFallback(t *testing.T, j job, decider step) {
	t.Helper()

	if got := j.Env["APP_CONFIGURED"]; got != "${{ secrets.APP_CLIENT_ID != '' }}" {
		t.Errorf("the job env holds APP_CONFIGURED %v, want ${{ secrets.APP_CLIENT_ID != '' }}: `if:` cannot read secrets, "+
			"so a job-level env says whether the App is there", got)
	}

	minting := stepUsing(j, "actions/create-github-app-token")
	if minting < 0 {
		t.Fatal("no step mints the App's token with actions/create-github-app-token")
	}
	mint := j.Steps[minting]
	if !pinnedUse.MatchString(mint.Uses) {
		t.Errorf("the token is minted by %q, want the action pinned by its 40-character commit", mint.Uses)
	}
	wantWith := map[string]any{
		"client-id":                "${{ secrets.APP_CLIENT_ID }}",
		"private-key":              "${{ secrets.APP_PRIVATE_KEY }}",
		"permission-contents":      "write",
		"permission-pull-requests": "write",
	}
	if !maps.Equal(mint.With, wantWith) {
		t.Errorf("the token is minted with %v, want %v: no other permission, and no owner or repositories, which leaves "+
			"it on this repository alone", mint.With, wantWith)
	}
	for _, want := range []string{fmt.Sprintf(runsHere, decider.ID), "env.APP_CONFIGURED == 'true'"} {
		if !strings.Contains(mint.If, want) {
			t.Errorf("the token is minted `if: %s`, want it to carry %s", mint.If, want)
		}
	}

	committing := stepRunning(j, "git -c core.hooksPath=/dev/null commit")
	pushing := stepRunning(j, "git -c core.hooksPath=/dev/null push")
	opening := stepRunning(j, "gh pr create")
	if committing < 0 || committing >= minting || minting >= pushing || pushing >= opening {
		t.Errorf("the commit is step %d, the token's minting %d, the push %d and the pull request %d: the token is minted "+
			"once the commit exists, and only for what it writes", committing, minting, pushing, opening)
	}

	wantToken := "${{ steps." + mint.ID + ".outputs.token || github.token }}"
	if got := j.Steps[pushing].Env["GH_TOKEN"]; got != wantToken {
		t.Errorf("the push has GH_TOKEN %v, want %s: the App's token, or GITHUB_TOKEN when there is no App, which gh's credential "+
			"helper reads when git asks for it", got, wantToken)
	}
	if got := j.Steps[opening].Env["GH_TOKEN"]; got != wantToken {
		t.Errorf("the pull request is opened with GH_TOKEN %v, want %s", got, wantToken)
	}
	checkTheTokenIsInNoURL(t, j, j.Steps[pushing])
}

// checkTheTokenIsInNoURL holds the push to the one way that keeps its token out of a URL, a command line and a file: the
// credential helper of gh, set up in the step and asked by git when it pushes, which reads the token from GH_TOKEN. No script of
// the workflow names the user a token is put in a URL under, and the push names the remote by its name.
func checkTheTokenIsInNoURL(t *testing.T, j job, push step) {
	t.Helper()

	for _, s := range j.Steps {
		if strings.Contains(s.Run, "x-access-token") {
			t.Errorf("step %q runs a script that holds x-access-token, want no token in a URL: a command line is a log, and the "+
				"constraint is no token, code or secret in a log, a URL or an error", s.Name)
		}
	}
	setup := strings.Index(push.Run, "gh auth setup-git")
	pushing := strings.Index(push.Run, "git -c core.hooksPath=/dev/null push origin ")
	switch {
	case setup < 0:
		t.Errorf("step %q does not run gh auth setup-git: git would have no credential to push with, or the token would be in the URL", push.Name)
	case pushing < 0:
		t.Errorf("step %q does not run `git -c core.hooksPath=/dev/null push origin`, want the push to the remote by its name", push.Name)
	case setup > pushing:
		t.Errorf("step %q sets up the credential helper after it pushes, want it before", push.Name)
	}
	for _, line := range strings.Split(push.Run, "\n") {
		if strings.Contains(line, "git ") && strings.Contains(line, "push") && strings.Contains(line, "://") {
			t.Errorf("step %q pushes with `%s`, want the remote by its name: a URL on a command line is where a token would be", push.Name, strings.TrimSpace(line))
		}
	}
}

// attestedVersion is the version the attestation step is run for: a directory of this name holds the files it reads.
const attestedVersion = "9.9.9"

// checkTheAttestationFailsTheJob holds the step that verifies to what it is there for: every file the vendoring
// wrote has its attestation verified against quorum's repository, and the one that does not verify fails the job
// before any step that commits. The script runs against a gh that records its calls, so an edit that lets the step
// pass whatever the attestations say (a status ignored, one file named, the directory not read) fails on what the
// script does and not on how it is written. What cannot run, the step's own settings and its first line, is read.
func checkTheAttestationFailsTheJob(t *testing.T, j job) {
	t.Helper()

	at := stepRunning(j, "gh attestation verify")
	if at < 0 {
		t.Fatal("no step runs gh attestation verify")
	}
	verify := j.Steps[at]
	files := []string{"one.json", "two.json", "three.json"}

	t.Run("a failed verification stops the job before any step that commits", func(t *testing.T) {
		if verify.ContinueOnError != nil && verify.ContinueOnError != false {
			t.Errorf("step %q has continue-on-error %v, want none: a file that does not verify would not fail the job",
				verify.Name, verify.ContinueOnError)
		}
		for _, s := range j.Steps[at:] {
			for _, status := range []string{"always()", "failure()", "cancelled()"} {
				if strings.Contains(s.If, status) {
					t.Errorf("step %q runs `if: %s`, want no step from the verification on to run after a failure: "+
						"it would commit what was not verified", s.Name, s.If)
				}
			}
		}
	})

	t.Run("the script stops at the first command that fails", func(t *testing.T) {
		first := ""
		for _, line := range strings.Split(verify.Run, "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				first = line
				break
			}
		}
		if first != "set -euo pipefail" {
			t.Errorf("step %q starts with `%s`, want `set -euo pipefail`: the loop would go on after a file that does not verify",
				verify.Name, first)
		}
		if strings.Contains(verify.Run, "set +e") {
			t.Errorf("step %q runs `set +e`, want a failed command to end the script", verify.Name)
		}
	})

	t.Run("each file of the vendored directory is verified against quorum's repository", func(t *testing.T) {
		calls, code, out := runTheAttestationScript(t, verify.Run, files, "")
		if code != 0 {
			t.Fatalf("the script exits %d though every attestation verifies:\n%s", code, out)
		}
		want := make([]string, 0, len(files))
		for _, name := range files {
			want = append(want, "attestation verify internal/contracts/quorum/"+attestedVersion+"/"+name+" --repo "+quorumRepository)
		}
		slices.Sort(calls)
		slices.Sort(want)
		if !slices.Equal(calls, want) {
			t.Errorf("gh was called with %q, want one verification of each file the vendoring wrote: %q", calls, want)
		}
	})

	t.Run("a file whose attestation does not verify fails the step", func(t *testing.T) {
		calls, code, _ := runTheAttestationScript(t, verify.Run, files, "two.json")
		if code == 0 {
			t.Errorf("the script exits 0 though gh failed on two.json (it was called with %q): the job would go on to commit "+
				"a file nobody verified", calls)
		}
	})

	t.Run("a directory with no file fails the step", func(t *testing.T) {
		calls, code, _ := runTheAttestationScript(t, verify.Run, nil, "")
		if code == 0 {
			t.Errorf("the script exits 0 for a directory with no file (gh was called with %q): a vendoring that wrote "+
				"nothing would have nothing verified, and a commit of nothing it checked", calls)
		}
	})
}

// runTheAttestationScript runs the script as the runner runs a step with no shell named (bash -e), in a directory
// that holds the files under internal/contracts/quorum/attestedVersion. The gh it finds first records each call's
// arguments and fails for a call that names failOn. It returns the calls, one per element, and the exit code.
func runTheAttestationScript(t *testing.T, script string, files []string, failOn string) (calls []string, code int, out string) {
	t.Helper()

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal("bash is not on the PATH: the workflow's scripts run in it")
	}
	root, bin := t.TempDir(), t.TempDir()
	vendored := filepath.Join(root, "internal", "contracts", "quorum", attestedVersion)
	if err := os.MkdirAll(vendored, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(vendored, name), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gh := `#!/bin/sh
printf '%s\n' "$*" >> "$GH_CALLS"
if [ -n "$GH_FAIL_ON" ]; then
  case "$*" in *"$GH_FAIL_ON"*) exit 1 ;; esac
fi
`
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o700); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(bin, "calls")

	cmd := exec.CommandContext(t.Context(), bash, "-e", "-c", script)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"VERSION="+attestedVersion, "GH_CALLS="+record, "GH_FAIL_ON="+failOn)
	output, runErr := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case errors.As(runErr, &exit):
		code = exit.ExitCode()
	case runErr != nil:
		t.Fatalf("the script did not run: %v", runErr)
	}
	if data, readErr := os.ReadFile(record); readErr == nil && strings.TrimSpace(string(data)) != "" {
		calls = strings.Split(strings.TrimSpace(string(data)), "\n")
	}
	return calls, code, string(output)
}

// checkTheApprovalIsTheFallbacksAlone holds the body of the pull request to what each token does. A pull request
// that GITHUB_TOKEN opens starts no run of the workflows by itself: its checks wait for an approval. One that the
// App's token opens runs them as any other, and the body says so. The sentence in the wrong branch, or outside
// both, would tell a reader to approve a run that starts on its own, or to wait for none that never comes.
func checkTheApprovalIsTheFallbacksAlone(t *testing.T, j job) {
	t.Helper()

	const waiting, running = "wait for an approval", "checks run as those of any pull request"
	at := stepRunning(j, "gh pr create")
	if at < 0 {
		t.Fatal("no step runs gh pr create")
	}
	script := j.Steps[at].Run
	where := regexp.MustCompile(`(?ms)^if \[ "\$APP_CONFIGURED" = "true" \]; then\n(.*?)\n^else\n(.*?)\n^fi$`).
		FindStringSubmatchIndex(script)
	if where == nil {
		t.Fatalf("step %q has no `if [ \"$APP_CONFIGURED\" = \"true\" ]; then ... else ... fi` that words the body for each token",
			j.Steps[at].Name)
	}
	app, fallback := script[where[2]:where[3]], script[where[4]:where[5]]

	if !strings.Contains(app, running) {
		t.Errorf("the body's words for the App's token do not say its %s", running)
	}
	if strings.Contains(app, waiting) {
		t.Errorf("the body's words for the App's token say its checks %s: they run on their own, as any pull request's", waiting)
	}
	if !strings.Contains(fallback, waiting) {
		t.Errorf("the body's words for GITHUB_TOKEN do not say its checks %s: they do not run until a person approves them", waiting)
	}
	if strings.Contains(fallback, running) {
		t.Errorf("the body's words for GITHUB_TOKEN say its %s: they wait for an approval", running)
	}
	if got, inFallback := strings.Count(script, waiting), strings.Count(fallback, waiting); got != inFallback {
		t.Errorf("the script says %q %d times, %d of them outside the branch for GITHUB_TOKEN: it belongs there alone",
			waiting, got, got-inFallback)
	}

	// What a branch words is what the body holds: both name one variable, and the body reads it after the branches.
	words := regexp.MustCompile(`(?m)^\s*(\w+)="`)
	appVar, fallbackVar := words.FindStringSubmatch(app), words.FindStringSubmatch(fallback)
	if appVar == nil || fallbackVar == nil || appVar[1] != fallbackVar[1] {
		t.Fatalf("the two branches word the body in %v and %v, want one variable each way: the body holds one of them",
			appVar, fallbackVar)
	}
	if !strings.Contains(script[where[1]:], "${"+appVar[1]+"}") {
		t.Errorf("the script never reads ${%s} after the branches: the body would not say what its checks do", appVar[1])
	}
}

// Nothing the workflow reads from outside runs as code or names a path unchecked: the tag of quorum's latest
// release is a value quorum's repository wrote, and it is matched against one pattern before anything uses it.
func TestTheVendoringWorkflowTreatsWhatItReadsAsData(t *testing.T) {
	_, j := vendoring(t)

	if j.Name == "" || j.TimeoutMinutes <= 0 {
		t.Errorf("the job is named %q and times out after %d minutes, want both set", j.Name, j.TimeoutMinutes)
	}

	release := stepRunning(j, "gh release view --repo "+quorumRepository)
	if release < 0 || !strings.Contains(j.Steps[release].Run, "--json tagName") ||
		!strings.Contains(j.Steps[release].Run, `^v[0-9]+\.[0-9]+\.[0-9]+$`) {
		t.Error("the step that reads quorum's latest release must ask for its tagName and match it against " +
			`^v[0-9]+\.[0-9]+\.[0-9]+$ before anything uses it`)
	}

	checkouts := 0
	gitWrites := regexp.MustCompile(`\b(commit|push)\b`)
	for _, s := range j.Steps {
		if strings.Contains(s.Run, "${{") {
			t.Errorf("step %q runs a script with an expression in it: pass the value through env, "+
				"which the shell reads as data and never as code", s.Name)
		}
		if strings.HasPrefix(s.Uses, "actions/checkout@") {
			checkouts++
			if s.With["persist-credentials"] != false {
				t.Errorf("step %q checks out with persist-credentials %v, want false: only the push carries a token, through gh's credential helper",
					s.Name, s.With["persist-credentials"])
			}
		}
		for _, line := range strings.Split(s.Run, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "git ") && gitWrites.MatchString(line) && !strings.Contains(line, "-c core.hooksPath=/dev/null") {
				t.Errorf("step %q runs `%s`, want no hook of the checkout to run: -c core.hooksPath=/dev/null", s.Name, line)
			}
			if strings.HasPrefix(line, "git add") && !strings.HasPrefix(line, "git add -- ") {
				t.Errorf("step %q runs `%s`, want the paths it commits named after `--`: nothing else the job left in "+
					"the working tree is committed", s.Name, line)
			}
		}
	}
	if checkouts != 1 {
		t.Errorf("the job checks the repository out %d times, want once", checkouts)
	}

	for _, want := range []struct{ command, text string }{
		{"git -c core.hooksPath=/dev/null commit", `--message "` + vendoringMessage + `"`},
		{"git -c core.hooksPath=/dev/null push", `"HEAD:refs/heads/` + vendoringBranch + `"`},
		{"gh pr create", `--head "` + vendoringBranch + `"`},
		{"gh pr create", `--title "` + vendoringMessage + `"`},
		{"gh pr create", "stored unread"},
		{"gh pr create", "Allow GitHub Actions to create and approve pull requests"},
	} {
		at := stepRunning(j, want.command)
		if at < 0 || !strings.Contains(j.Steps[at].Run, want.text) {
			t.Errorf("the step that runs %q does not hold %s", want.command, want.text)
		}
	}

	checkTheApprovalIsTheFallbacksAlone(t, j)

	branchAsked := slices.ContainsFunc(j.Steps, func(s step) bool {
		return strings.Contains(s.Run, "gh api") && strings.Contains(s.Run, "heads/"+vendoringBranch)
	})
	if !branchAsked {
		t.Error("no step asks the remote for the branch " + vendoringBranch + ": a re-run, or the next week's run, " +
			"would fail on the push or open a second pull request")
	}

	for _, setup := range []struct{ action, input, want string }{
		{"actions/setup-go", "go-version-file", "go.mod"},
		{"oven-sh/setup-bun", "bun-version-file", "web/package.json"},
	} {
		at := stepUsing(j, setup.action)
		if at < 0 {
			t.Errorf("no step sets %s up, which make generate needs", setup.action)
			continue
		}
		if got := j.Steps[at].With[setup.input]; got != setup.want {
			t.Errorf("%s reads its version from %v, want %s: the pin the rest of the repository holds", setup.action, got, setup.want)
		}
	}
	if at := stepUsing(j, "actions/setup-go"); at >= 0 && j.Steps[at].With["cache"] != false {
		t.Errorf("setup-go caches (%v): cache.yml saves the one snapshot of each key, and this job would race it", j.Steps[at].With["cache"])
	}
}
