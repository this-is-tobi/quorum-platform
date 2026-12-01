package repo

import (
	"regexp"
	"strings"
	"testing"
)

// Go's version is stated in three files, and one pull request has to move all
// of them. go.mod's directive is what CI reads through go-version-file.
// mise.toml is what a person working here builds with. And the golang image the
// Dockerfile builds in compiles the image that ships.
//
// Renovate moves them together, but only because renovate.json tells it to
// touch a go directive: by default it never proposes a new one. Without that, a
// Go security release would move the Dockerfile and mise.toml and leave go.mod
// on the release before it, so the image would be built on the patched standard
// library and CI's dependency scan on the old one.
//
// Bun's is the same story in three other places: mise.toml, what a person builds
// the web app with; web/package.json's packageManager, what the CI jobs detect and
// install; the oven/bun image the Dockerfile builds the app in; and the
// RUNTIME_VERSION each web job of ci.yml hands the catalogue, which would otherwise
// run the latest Bun.
type pin struct {
	file string
	read *regexp.Regexp
}

var goPins = []pin{
	{"go.mod", regexp.MustCompile(`(?m)^go (\d+\.\d+\.\d+)$`)},
	{"mise.toml", regexp.MustCompile(`(?m)^go = "(\d+\.\d+\.\d+)"$`)},
	{"Dockerfile", regexp.MustCompile(`(?m)^FROM golang:(\d+\.\d+\.\d+)[-@ ]`)},
}

var bunPins = []pin{
	{"mise.toml", regexp.MustCompile(`(?m)^bun = "(\d+\.\d+\.\d+)"$`)},
	{"web/package.json", regexp.MustCompile(`"packageManager": "bun@(\d+\.\d+\.\d+)"`)},
	{"Dockerfile", regexp.MustCompile(`(?m)^FROM oven/bun:(\d+\.\d+\.\d+)[-@ ]`)},
	{".github/workflows/ci.yml", regexp.MustCompile(`(?m)^\s+RUNTIME_VERSION: (\d+\.\d+\.\d+)$`)},
}

func TestEveryGoPinNamesTheSameRelease(t *testing.T) {
	sameRelease(t, "Go", goPins, "a pin left behind is a pipeline or an image built on the older standard library")
}

func TestEveryBunPinNamesTheSameRelease(t *testing.T) {
	sameRelease(t, "Bun", bunPins, "a pin left behind is a web app built with one Bun here and another in CI or in the image")
}

func sameRelease(t *testing.T, tool string, pins []pin, cost string) {
	t.Helper()
	root := repoRoot(t)
	var stated []string
	releases := map[string]bool{}
	for _, p := range pins {
		found := p.read.FindAllStringSubmatch(readFile(t, root, p.file), -1)
		if len(found) == 0 {
			t.Fatalf("%s no longer states %s's version in a form this test reads; "+
				"if the line moved or changed shape, move this test with it", p.file, tool)
		}
		for _, m := range found {
			stated = append(stated, p.file+" "+m[1])
			releases[m[1]] = true
		}
	}
	if len(releases) > 1 {
		t.Fatalf("%s's version differs between the files that state it: %s. One pull request moves "+
			"all of them, and %s", tool, strings.Join(stated, ", "), cost)
	}
}
