package repo

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// dockerfileLines is the Dockerfile's instructions, each one line, with its
// comments and its blank lines left out.
func dockerfileLines(t *testing.T) []string {
	t.Helper()
	var lines []string
	for _, line := range strings.Split(readFile(t, repoRoot(t), "Dockerfile"), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}

var (
	fromLine   = regexp.MustCompile(`^FROM\s+(\S+)(?:\s+AS\s+(\S+))?$`)
	pinnedFrom = regexp.MustCompile(`^[^@\s]+@sha256:[0-9a-f]{64}$`)
)

// A tag moves under a build: a base image is named by the digest it was reviewed at, and Renovate
// moves the tag and the digest together.
func TestEveryImageOfTheDockerfileIsPinnedByDigest(t *testing.T) {
	froms := 0
	for _, line := range dockerfileLines(t) {
		if !strings.HasPrefix(line, "FROM ") {
			continue
		}
		froms++
		match := fromLine.FindStringSubmatch(line)
		if match == nil {
			t.Errorf("%q is a FROM this test cannot read: write it as FROM image@sha256:<digest> [AS stage]", line)
			continue
		}
		if !pinnedFrom.MatchString(match[1]) {
			t.Errorf("%q names its image by a tag: pin it by digest, image:tag@sha256:<64 hexadecimal characters>", line)
		}
	}
	if froms == 0 {
		t.Fatal("found no FROM in the Dockerfile, which cannot be right")
	}
}

// A build with no --target builds the last stage, so what ships is whatever stage ends the file. The
// test provider's stages and the runner's sit before it, and nothing else may be added after the
// platform's.
func TestTheLastStageOfTheDockerfileIsThePlatform(t *testing.T) {
	lines := dockerfileLines(t)
	last := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "FROM ") {
			last = i
		}
	}
	if last < 0 {
		t.Fatal("found no FROM in the Dockerfile")
	}
	if match := fromLine.FindStringSubmatch(lines[last]); match == nil || match[2] != "" {
		t.Errorf("the last stage is %q, want one with no name: a build with no --target must be the platform", lines[last])
	}

	want := map[string]string{
		"USER":       "USER 65532:65532",
		"ENTRYPOINT": `ENTRYPOINT ["/usr/local/bin/quorum-platform"]`,
		"CMD":        `CMD ["serve"]`,
	}
	for word, line := range want {
		var found []string
		for _, l := range lines[last:] {
			if strings.HasPrefix(l, word+" ") {
				found = append(found, l)
			}
		}
		if len(found) != 1 || found[0] != line {
			t.Errorf("the last stage has %v, want the one line %s", found, line)
		}
	}
}

// dockerStage is one stage of the Dockerfile: the name its FROM gives it, that FROM and the instructions up
// to the next one, each as dockerfileLines gives it.
type dockerStage struct {
	name  string
	from  string
	lines []string
}

func dockerfileStages(t *testing.T) []dockerStage {
	t.Helper()
	var stages []dockerStage
	for _, line := range dockerfileLines(t) {
		if strings.HasPrefix(line, "FROM ") {
			stage := dockerStage{from: line}
			if match := fromLine.FindStringSubmatch(line); match != nil {
				stage.name = match[2]
			}
			stages = append(stages, stage)
			continue
		}
		if len(stages) > 0 {
			stages[len(stages)-1].lines = append(stages[len(stages)-1].lines, line)
		}
	}
	return stages
}

func stageIndex(stages []dockerStage, name string) int {
	return slices.IndexFunc(stages, func(s dockerStage) bool { return s.name == name })
}

// quorum-runner is published as an image beside the platform's, and what it holds is the one binary in
// the base the platform runs on: a static binary that links nothing, so the base's CA bundle and its
// numeric user are all it asks of an image. The stage is built from a stage of its own that never runs
// the web build, and it sits before the platform's, which stays the last.
func TestTheRunnerStageIsStaticDistrolessNonroot(t *testing.T) {
	stages := dockerfileStages(t)
	runner, build := stageIndex(stages, "quorum-runner"), stageIndex(stages, "quorum-runner-build")
	if runner < 0 || build < 0 {
		t.Fatalf("the Dockerfile has the stage quorum-runner at %d and quorum-runner-build at %d, want both: "+
			"`docker build --target quorum-runner` is the image a release publishes", runner, build)
	}
	if build > runner {
		t.Errorf("quorum-runner-build is stage %d and quorum-runner stage %d, want the build first", build, runner)
	}
	last := len(stages) - 1
	if runner >= last || build >= last {
		t.Errorf("the runner's stages end at %d, want them before the platform's, stage %d: a build with no --target must be the platform", max(runner, build), last)
	}

	base := regexp.MustCompile(`^FROM (gcr\.io/distroless/static-debian13:nonroot@sha256:[0-9a-f]{64}) AS quorum-runner$`).
		FindStringSubmatch(stages[runner].from)
	if base == nil {
		t.Fatalf("the runner's stage is %q, want FROM gcr.io/distroless/static-debian13:nonroot@sha256:<digest> AS quorum-runner", stages[runner].from)
	}
	if platform := fromLine.FindStringSubmatch(stages[last].from); platform == nil || platform[1] != base[1] {
		t.Errorf("the runner's base is %s and the platform's is %q, want one base: the two images are rebuilt on the same security releases", base[1], stages[last].from)
	}

	wantRunner := []string{
		"COPY --from=quorum-runner-build /out/quorum-runner /usr/local/bin/quorum-runner",
		"USER 65532:65532",
		`ENTRYPOINT ["/usr/local/bin/quorum-runner"]`,
	}
	if !slices.Equal(stages[runner].lines, wantRunner) {
		t.Errorf("the runner's stage holds %q, want %q: the binary alone, a numeric user and the binary as the entrypoint", stages[runner].lines, wantRunner)
	}

	if !strings.HasPrefix(stages[build].from, "FROM golang:") {
		t.Errorf("quorum-runner-build is %q, want a golang stage of its own: the web app is built for the platform alone", stages[build].from)
	}
	steps := strings.Join(stages[build].lines, " ")
	if strings.Contains(steps, "--from=") {
		t.Errorf("quorum-runner-build holds %q, want nothing taken from another stage: the web build stays the platform's", steps)
	}
	for _, flag := range []string{"CGO_ENABLED=0", "-trimpath", "-X main.version=${VERSION}", "-X main.commit=${COMMIT}", "-o /out/quorum-runner", "./cmd/quorum-runner"} {
		if !strings.Contains(steps, flag) {
			t.Errorf("quorum-runner-build holds %q, want it to build with %s", steps, flag)
		}
	}
}
