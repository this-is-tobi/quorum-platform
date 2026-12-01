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
// The Bun pin joins this test with the web app that states it (web/package.json
// and the oven/bun image), when that arrives.
var goPins = []struct {
	file string
	read *regexp.Regexp
}{
	{"go.mod", regexp.MustCompile(`(?m)^go (\d+\.\d+\.\d+)$`)},
	{"mise.toml", regexp.MustCompile(`(?m)^go = "(\d+\.\d+\.\d+)"$`)},
	{"Dockerfile", regexp.MustCompile(`(?m)^FROM golang:(\d+\.\d+\.\d+)[-@ ]`)},
}

func TestEveryGoPinNamesTheSameRelease(t *testing.T) {
	root := repoRoot(t)
	var stated []string
	releases := map[string]bool{}
	for _, pin := range goPins {
		found := pin.read.FindAllStringSubmatch(readFile(t, root, pin.file), -1)
		if len(found) == 0 {
			t.Fatalf("%s no longer states Go's version in a form this test reads; "+
				"if the line moved or changed shape, move this test with it", pin.file)
		}
		for _, m := range found {
			stated = append(stated, pin.file+" "+m[1])
			releases[m[1]] = true
		}
	}
	if len(releases) > 1 {
		t.Fatalf("Go's version differs between the files that state it: %s. One pull request moves "+
			"all of them, and a pin left behind is a pipeline or an image built on the older "+
			"standard library", strings.Join(stated, ", "))
	}
}
