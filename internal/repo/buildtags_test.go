package repo

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

// A file under a build tag is invisible to every tool that is not told the tag: it is not vetted, not
// linted, and a finding in it surfaces the day somebody runs the one command that names it. The tags
// the tree uses are held by three places, each of which a tool reads on its own: golangci-lint's
// configuration, `make vet`, and the lint job's BUILD_TAGS (the catalogue runs go vet once per element).

// goBuildTags are the tags a `//go:build` line of the tree names on its own: `chart` and `e2e`, and
// not `!race`, which only leaves a file out of a build that has the tag.
func goBuildTags(t *testing.T, root string) []string {
	t.Helper()
	line := regexp.MustCompile(`(?m)^//go:build (.+)$`)
	var tags []string
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", ".tools", ".superpowers", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, ".go") {
			return nil
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		for _, found := range line.FindAllStringSubmatch(string(raw), -1) {
			for _, term := range regexp.MustCompile(`[A-Za-z0-9_.]+|!+[A-Za-z0-9_.]+`).FindAllString(found[1], -1) {
				if !strings.HasPrefix(term, "!") && !slices.Contains(tags, term) {
					tags = append(tags, term)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(tags)
	return tags
}

func TestEveryBuildTagIsVettedAndLinted(t *testing.T) {
	root := repoRoot(t)
	tags := goBuildTags(t, root)
	if !slices.Equal(tags, []string{"chart", "e2e"}) {
		t.Fatalf("the tree's build tags are %v, want [chart e2e] (a new tag is named in the three places below, and here)", tags)
	}

	var linter struct {
		Run struct {
			BuildTags []string `yaml:"build-tags"`
		} `yaml:"run"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, root, ".golangci.yml")), &linter); err != nil {
		t.Fatal(err)
	}

	vet := regexp.MustCompile(`(?m)^vet:.*\n((?:\t.*\n)+)`).FindStringSubmatch(readFile(t, root, "Makefile"))
	if vet == nil {
		t.Fatal("the Makefile has no vet recipe")
	}
	var vetted []string
	for _, found := range regexp.MustCompile(`-tags[ =]"?([A-Za-z0-9_,]+)`).FindAllStringSubmatch(vet[1], -1) {
		vetted = append(vetted, strings.Split(found[1], ",")...)
	}

	var lintTags []string
	if raw, ok := ciJob(t, "lint").With["BUILD_TAGS"].(string); !ok {
		t.Error("ci.yml's lint job passes no BUILD_TAGS")
	} else {
		var elements []string
		if err := json.Unmarshal([]byte(raw), &elements); err != nil {
			t.Fatalf("lint's BUILD_TAGS %q is not a JSON array of strings: %v", raw, err)
		}
		for _, element := range elements {
			lintTags = append(lintTags, strings.Split(element, ",")...)
		}
		if !slices.Contains(elements, "") {
			t.Errorf("lint's BUILD_TAGS %q lacks the empty element: the pass with no tag is the one every other file is vetted by", raw)
		}
	}

	for _, tag := range tags {
		for place, held := range map[string][]string{
			".golangci.yml run.build-tags": linter.Run.BuildTags,
			"the Makefile's vet recipe":    vetted,
			"ci.yml's lint job BUILD_TAGS": lintTags,
		} {
			if !slices.Contains(held, tag) {
				t.Errorf("the tag %q is named by a //go:build line and not by %s (it holds %v): files under it are neither vetted nor linted there", tag, place, held)
			}
		}
	}
}

// TestEveryTestBuiltWithoutTheRaceDetectorIsRunByTestPerf: `make test` runs under the race detector, so it builds no file of the
// tag !race, and `make test-perf` runs what PERF_TESTS names in the packages PERF_PKGS lists: a test of the tag outside either
// runs nowhere, and nothing says so.
func TestEveryTestBuiltWithoutTheRaceDetectorIsRunByTestPerf(t *testing.T) {
	root := repoRoot(t)
	makefile := readFile(t, root, "Makefile")
	set := func(variable string) string {
		found := regexp.MustCompile(`(?m)^` + variable + ` := (.+)$`).FindStringSubmatch(makefile)
		if found == nil {
			t.Fatalf("the Makefile sets no %s", variable)
		}
		return found[1]
	}
	named, packages := regexp.MustCompile(set("PERF_TESTS")), strings.Fields(set("PERF_PKGS"))

	tagged := regexp.MustCompile(`(?m)^//go:build .*!race\b`)
	declared := regexp.MustCompile(`(?m)^func ((?:Test|Fuzz)\w*)\(\w+ \*testing\.[TF]\)`)
	found := 0
	for _, tree := range []string{"cmd", "internal", "test"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(file string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(file, "_test.go") {
				return err
			}
			raw, err := os.ReadFile(file)
			if err != nil || !tagged.Match(raw) {
				return err
			}
			dir, err := filepath.Rel(root, filepath.Dir(file))
			if err != nil {
				return err
			}
			pkg := "./" + filepath.ToSlash(dir) + "/"
			for _, declaration := range declared.FindAllSubmatch(raw, -1) {
				found++
				name := string(declaration[1])
				if !named.MatchString(name) {
					t.Errorf("%s is built without the race detector alone and PERF_TESTS does not name it: no target runs it", name)
				}
				if !slices.Contains(packages, pkg) {
					t.Errorf("%s is built without the race detector alone and PERF_PKGS does not list %s: no target runs it", name, pkg)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if found == 0 {
		t.Fatal("found no test of the tag !race, though the timing tests are of it: this test read nothing")
	}
}
