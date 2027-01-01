package repo

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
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
// Bun's is the same story in other places: mise.toml, what a person builds the web
// app with; web/package.json's packageManager, what the CI jobs detect and install,
// and its @types/bun, what the Bun code of web/build is type checked against; the
// oven/bun image the Dockerfile builds the app in; and the RUNTIME_VERSION each web
// job of ci.yml hands the catalogue, which would otherwise run the latest Bun.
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
	{"web/package.json", regexp.MustCompile(`"@types/bun": "(\d+\.\d+\.\d+)"`)},
	{"Dockerfile", regexp.MustCompile(`(?m)^FROM oven/bun:(\d+\.\d+\.\d+)[-@ ]`)},
	{".github/workflows/ci.yml", regexp.MustCompile(`(?m)^\s+RUNTIME_VERSION: (\d+\.\d+\.\d+)$`)},
}

func TestEveryGoPinNamesTheSameRelease(t *testing.T) {
	sameRelease(t, "Go", goPins, "a pin left behind is a pipeline or an image built on the older standard library")
}

func TestEveryBunPinNamesTheSameRelease(t *testing.T) {
	sameRelease(t, "Bun", bunPins, "a pin left behind is a web app built with one Bun here and another in CI or in the image")
}

// Renovate reads no locked version from Bun's lock file, so it proposes nothing for a release that a range already takes
// in: `^8.4.0` hid Vite's 8.4.6. An exact version has each release proposed, and tested before it is used.
func TestEveryWebPackageIsPinnedToOneVersion(t *testing.T) {
	var manifest struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal([]byte(readFile(t, repoRoot(t), "web/package.json")), &manifest); err != nil {
		t.Fatalf("web/package.json is not read: %v", err)
	}
	if len(manifest.Dependencies) == 0 || len(manifest.DevDependencies) == 0 {
		t.Fatal("web/package.json names no dependencies or no devDependencies; if they moved, move this test with them")
	}
	exact := regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)
	for _, packages := range []map[string]string{manifest.Dependencies, manifest.DevDependencies} {
		for _, name := range slices.Sorted(maps.Keys(packages)) {
			if version := packages[name]; !exact.MatchString(version) {
				t.Errorf("web/package.json takes %s at %q: write the one version that web/bun.lock holds, as `bun add` "+
					"does from web/, or Renovate never proposes a release inside the range", name, version)
			}
		}
	}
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

// goreleaserConfig is the part of .goreleaser.yaml this test reads.
type goreleaserConfig struct {
	Version int `yaml:"version"`
	Builds  []struct {
		Main         string   `yaml:"main"`
		Binary       string   `yaml:"binary"`
		Env          []string `yaml:"env"`
		Goos         []string `yaml:"goos"`
		Goarch       []string `yaml:"goarch"`
		Flags        []string `yaml:"flags"`
		Ldflags      []string `yaml:"ldflags"`
		ModTimestamp string   `yaml:"mod_timestamp"`
	} `yaml:"builds"`
	Archives []struct {
		Formats      []string `yaml:"formats"`
		NameTemplate string   `yaml:"name_template"`
		Files        []struct {
			Src  string `yaml:"src"`
			Info struct {
				Mtime string `yaml:"mtime"`
			} `yaml:"info"`
		} `yaml:"files"`
	} `yaml:"archives"`
	Checksum struct {
		NameTemplate string `yaml:"name_template"`
		Algorithm    string `yaml:"algorithm"`
	} `yaml:"checksum"`
	Release struct {
		Mode string `yaml:"mode"`
	} `yaml:"release"`
}

// What a release attaches is a binary a person copies to a machine of their own or a CI runner, so it is
// the one binary of ./cmd/quorum-runner, static and the same bytes from the same commit: CGO off, the
// build machine's paths trimmed, the symbol table dropped, and the files' times the commit's and not the
// build's. It stamps a version and a commit that the binary can say, and `-X` on a variable the package
// does not declare is dropped in silence, so the two names are read from the source. The archives are
// named as the page tells a person to pattern-match them, the checksums file is the one attest-go reads,
// and a release release-please already made keeps its notes: GoReleaser only attaches to it.
func TestTheGoReleaserConfigIsStaticAndReproducible(t *testing.T) {
	root := repoRoot(t)
	var config goreleaserConfig
	if err := yaml.Unmarshal([]byte(readFile(t, root, ".goreleaser.yaml")), &config); err != nil {
		t.Fatalf(".goreleaser.yaml is not a configuration this test can read: %v", err)
	}

	if config.Version != 2 {
		t.Errorf(".goreleaser.yaml is version %d, want 2, which release-go.yml installs by default (~> v2)", config.Version)
	}
	if len(config.Builds) != 1 {
		t.Fatalf(".goreleaser.yaml has %d builds, want the one of quorum-runner", len(config.Builds))
	}
	build := config.Builds[0]
	if build.Main != "./cmd/quorum-runner" || build.Binary != "quorum-runner" {
		t.Errorf("the build is %q as %q, want ./cmd/quorum-runner as quorum-runner", build.Main, build.Binary)
	}
	if !slices.Equal(build.Env, []string{"CGO_ENABLED=0"}) {
		t.Errorf("the build's environment is %q, want CGO_ENABLED=0 alone: a static binary runs on any libc and in the distroless base", build.Env)
	}
	if !slices.Equal(build.Flags, []string{"-trimpath"}) {
		t.Errorf("the build's flags are %q, want -trimpath alone", build.Flags)
	}
	const wantLdflags = "-s -w -X main.version={{.Version}} -X main.commit={{.Commit}}"
	if got := strings.Join(build.Ldflags, " "); got != wantLdflags {
		t.Errorf("the build's ldflags are %q, want %q", got, wantLdflags)
	}
	if build.ModTimestamp != "{{ .CommitTimestamp }}" {
		t.Errorf("the build's mod_timestamp is %q, want the commit's, {{ .CommitTimestamp }}: two builds of a tag must be the same bytes", build.ModTimestamp)
	}
	goos, goarch := slices.Sorted(slices.Values(build.Goos)), slices.Sorted(slices.Values(build.Goarch))
	if !slices.Equal(goos, []string{"darwin", "linux"}) || !slices.Equal(goarch, []string{"amd64", "arm64"}) {
		t.Errorf("the build is for %v on %v, want darwin and linux on amd64 and arm64", goos, goarch)
	}

	declared := mainVariables(t, filepath.Join(root, "cmd", "quorum-runner", "main.go"))
	for _, name := range []string{"version", "commit"} {
		if !declared[name] {
			t.Errorf("cmd/quorum-runner declares no variable %s, which the ldflags' -X main.%s would set in silence", name, name)
		}
	}

	if len(config.Archives) != 1 {
		t.Fatalf(".goreleaser.yaml has %d archives, want one", len(config.Archives))
	}
	archive := config.Archives[0]
	if !slices.Equal(archive.Formats, []string{"tar.gz"}) {
		t.Errorf("the archives are %q, want tar.gz alone", archive.Formats)
	}
	if want := "quorum-runner_{{ .Version }}_{{ .Os }}_{{ .Arch }}"; archive.NameTemplate != want {
		t.Errorf("the archives are named %q, want %q, which the page's gh release download pattern reads", archive.NameTemplate, want)
	}
	var files []string
	for _, file := range archive.Files {
		files = append(files, file.Src)
		if file.Info.Mtime != "{{ .CommitDate }}" {
			t.Errorf("the archives carry %s with the time %q, want the commit's, {{ .CommitDate }}: a checkout's own file times would make two archives of one tag differ", file.Src, file.Info.Mtime)
		}
	}
	if !slices.Equal(files, []string{"LICENSE", "NOTICE"}) {
		t.Errorf("the archives carry %q beside the binary, want LICENSE and NOTICE: an Apache-2.0 work travels with them", files)
	}
	if config.Checksum.NameTemplate != "checksums.txt" || config.Checksum.Algorithm != "sha256" {
		t.Errorf("the checksums are %q by %q, want checksums.txt by sha256, the file attest-go.yml reads by default", config.Checksum.NameTemplate, config.Checksum.Algorithm)
	}
	if config.Release.Mode != "keep-existing" {
		t.Errorf("the release's mode is %q, want keep-existing: release-please made the release and wrote its notes, and GoReleaser only attaches to it", config.Release.Mode)
	}
}

// mainVariables is the package-level variables a Go file declares.
func mainVariables(t *testing.T, file string) map[string]bool {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	for _, decl := range parsed.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			for _, name := range spec.(*ast.ValueSpec).Names {
				declared[name.Name] = true
			}
		}
	}
	return declared
}
