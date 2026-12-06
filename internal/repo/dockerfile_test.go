package repo

import (
	"regexp"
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
// test provider's stages sit before it, and nothing else may be added after the platform's.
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
