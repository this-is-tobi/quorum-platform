package repo

import (
	"maps"
	"os"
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
	Uses        string         `yaml:"uses"`
	If          string         `yaml:"if"`
	Needs       any            `yaml:"needs"`
	Permissions any            `yaml:"permissions"`
	With        map[string]any `yaml:"with"`
	Secrets     map[string]any `yaml:"secrets"`
	Steps       []struct {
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
