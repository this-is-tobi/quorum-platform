package contracts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// releasesFS is a vendored tree as New reads it, holding the files of the embedded release
// under each of the versions named: the manifest's lists are what the tests change, and the
// schemas they read are the real ones.
func releasesFS(t *testing.T, family string, versions ...string) fstest.MapFS {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range Files {
		content, err := fs.ReadFile(embedded, path.Join("quorum", "0.18.0", name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = content
	}
	manifest := Manifest{}
	tree := fstest.MapFS{}
	for _, version := range versions {
		entry := Entry{Version: version, Family: family, Files: map[string]string{}}
		for name, content := range files {
			sum := sha256.Sum256(content)
			entry.Files[name] = hex.EncodeToString(sum[:])
			tree[path.Join(version, name)] = &fstest.MapFile{Data: content}
		}
		manifest.Versions = append(manifest.Versions, entry)
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	tree["manifest.json"] = &fstest.MapFile{Data: data}
	return tree
}

func held(t *testing.T, versions ...string) *Contracts {
	t.Helper()
	c, err := New(releasesFS(t, "v1", versions...))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestEveryVendoredFileMatchesItsManifestDigest(t *testing.T) {
	raw, err := fs.ReadFile(embedded, "quorum/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Versions) == 0 {
		t.Fatal("the manifest lists no release: the platform reads nothing")
	}

	listed := map[string]bool{"quorum/manifest.json": true}
	for i, entry := range manifest.Versions {
		if _, suites := entry.Files[PanelSuiteSchema]; !suites && i == len(manifest.Versions)-1 {
			t.Errorf("quorum %s, the newest release held, lists no %s, which an export of cases is checked against: vendor it again", entry.Version, PanelSuiteSchema)
		}
		for name, want := range entry.Files {
			file := path.Join("quorum", entry.Version, name)
			listed[file] = true
			content, err := fs.ReadFile(embedded, file)
			if err != nil {
				t.Errorf("quorum %s: %v", entry.Version, err)
				continue
			}
			sum := sha256.Sum256(content)
			if got := hex.EncodeToString(sum[:]); got != want {
				t.Errorf("%s hashes to %s, the manifest says %s", file, got, want)
			}
		}
	}

	// A file the manifest does not list is vendored, embedded and checked by nothing.
	err = fs.WalkDir(embedded, "quorum", func(file string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && !listed[file] {
			t.Errorf("%s is vendored and the manifest does not list it", file)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLoadHoldsEveryReleaseItVendoredAndRefusesNothing(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	first, last := c.Range()
	if first != "0.18.0" || last != "0.22.0" {
		t.Errorf("Range = %q to %q, want 0.18.0 to 0.22.0", first, last)
	}
	for _, version := range []string{"0.18.0", "0.19.0", "0.20.0", "0.21.0", "0.21.1", "0.22.0"} {
		if got := c.Classify(version); got.Kind != Held || got.Family != "v1" {
			t.Errorf("Classify(%s) = %+v, want held, family v1", version, got)
		}
	}
	if got := c.Classify("0.22.1"); got.Kind != Held || got.Family != "v1" {
		t.Errorf("Classify(0.22.1) = %+v, want held, family v1: a later patch of the last release", got)
	}
	if got := c.Classify("0.23.0"); got.Kind != Newer {
		t.Errorf("Classify(0.23.0) = %+v, want newer than the last held", got)
	}
	if again, _ := Load(); again != c {
		t.Error("Load compiled the schemas a second time: they are compiled once")
	}
}

// A suite is held to the schema of the newest release that has one: the older releases held have none, and need none.
func TestASuiteIsHeldToTheNewestSchemaOfOne(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	const (
		suite = `{"name":"acme-tune","kind":"panel","cases":[{"id":"acme-1-app-4","repo":"https://github.com/example/project",
			"commit":"2222222222222222222222222222222222222222","change":{"paths":["src/app.js"]},"label":true,"labelSource":"hand",
			"finding":{"profile":"security","file":"src/app.js","line":4,"category":"command-injection","claim":"It runs a shell."}}]}`
		noLine = `{"name":"acme-tune","kind":"panel","cases":[{"id":"acme-1-app-0","repo":"https://github.com/example/project",
			"commit":"2222222222222222222222222222222222222222","change":{"paths":["src/app.js"]},"label":true,"labelSource":"hand",
			"finding":{"profile":"security","file":"src/app.js","line":0,"category":"command-injection","claim":"It runs a shell."}}]}`
	)
	if err := c.CheckSuite([]byte(suite)); err != nil {
		t.Errorf("a suite of quorum's own page is refused: %v", err)
	}
	for name, doc := range map[string]string{"a case with no line": noLine, "no case": `{"name":"acme-tune","kind":"panel","cases":[]}`, "no JSON": "name: acme-tune"} {
		if err := c.CheckSuite([]byte(doc)); err == nil {
			t.Errorf("a suite with %s passes", name)
		}
	}
	if err := held(t, "0.18.0").CheckSuite([]byte(suite)); err == nil || !strings.Contains(err.Error(), PanelSuiteSchema) {
		t.Errorf("with no schema of a suite held the check says %v, want an error that names the file", err)
	}
	if err := (*Contracts)(nil).CheckSuite([]byte(suite)); err == nil {
		t.Error("with no release held a suite passes")
	}
}

// Two releases that have the schema: the older's here takes no suite at all.
func TestASuiteIsNotHeldToTheOlderOfTwoSchemas(t *testing.T) {
	newest, err := fs.ReadFile(embedded, path.Join("quorum", "0.22.0", PanelSuiteSchema))
	if err != nil {
		t.Fatal(err)
	}
	tree := releasesFS(t, "v1", "0.21.0", "0.22.0")
	list(t, tree, 0, PanelSuiteSchema, []byte(`{"not":{}}`))
	list(t, tree, 1, PanelSuiteSchema, newest)
	c, err := New(tree)
	if err != nil {
		t.Fatal(err)
	}

	err = c.CheckSuite([]byte(`{"name":"acme-tune","kind":"panel","cases":[{"id":"acme-1-app-4","repo":"https://github.com/example/project",
		"commit":"2222222222222222222222222222222222222222","change":{"paths":["src/app.js"]},"label":true,"labelSource":"hand",
		"finding":{"profile":"security","file":"src/app.js","line":4,"category":"command-injection","claim":"It runs a shell."}}]}`))

	if err != nil {
		t.Errorf("the suite is refused: %v, want it held to the schema of 0.22.0", err)
	}
}

func TestNewRefusesAFileItDoesNotKnow(t *testing.T) {
	tree := releasesFS(t, "v1", "0.18.0")
	list(t, tree, 0, "other.json", []byte("{}"))

	if _, err := New(tree); err == nil || !strings.Contains(err.Error(), "other.json") {
		t.Errorf("New = %v, want a refusal that names the file", err)
	}
}

// list adds a file to the nth release of a tree, and its digest to the manifest.
func list(t *testing.T, tree fstest.MapFS, nth int, name string, content []byte) {
	t.Helper()
	var manifest Manifest
	if err := json.Unmarshal(tree["manifest.json"].Data, &manifest); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	manifest.Versions[nth].Files[name] = hex.EncodeToString(sum[:])
	tree[path.Join(manifest.Versions[nth].Version, name)] = &fstest.MapFile{Data: content}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	tree["manifest.json"] = &fstest.MapFile{Data: data}
}

func TestNewRefusesAFileThatDiffersFromItsDigest(t *testing.T) {
	tree := releasesFS(t, "v1", "0.18.0")
	tree["0.18.0/"+ResultSchema] = &fstest.MapFile{Data: []byte(`{"type":"object"}`)}

	_, err := New(tree)

	if err == nil || !strings.Contains(err.Error(), ResultSchema+" does not match the manifest's digest") {
		t.Errorf("New = %v, want a refusal that names the file and the manifest's digest", err)
	}
}

func TestNewRefusesAManifestThatListsWhatItCannotRead(t *testing.T) {
	for name, edit := range map[string]func(*Manifest){
		"a pre-release":     func(m *Manifest) { m.Versions[0].Version = "0.19.0-rc.1" },
		"a build":           func(m *Manifest) { m.Versions[0].Version = "0.18.0+build.1" },
		"no semantic":       func(m *Manifest) { m.Versions[0].Version = "latest" },
		"no family":         func(m *Manifest) { m.Versions[0].Family = "" },
		"a file missing":    func(m *Manifest) { delete(m.Versions[0].Files, VectorsFile) },
		"an unknown file":   func(m *Manifest) { m.Versions[0].Files["other.json"] = strings.Repeat("0", 64) },
		"a digest too long": func(m *Manifest) { m.Versions[0].Files[VectorsFile] += "0" },
		"a version twice":   func(m *Manifest) { m.Versions = append(m.Versions, m.Versions[0]) },
	} {
		t.Run(name, func(t *testing.T) {
			tree := releasesFS(t, "v1", "0.18.0")
			var manifest Manifest
			if err := json.Unmarshal(tree["manifest.json"].Data, &manifest); err != nil {
				t.Fatal(err)
			}
			edit(&manifest)
			data, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			tree["manifest.json"] = &fstest.MapFile{Data: data}

			if _, err := New(tree); err == nil {
				t.Error("New read a manifest it must refuse")
			}
		})
	}
}

func TestClassifyReadsSemanticVersions(t *testing.T) {
	one := held(t, "0.18.0")
	two := held(t, "0.18.0", "0.20.0")
	cases := []struct {
		name     string
		c        *Contracts
		version  string
		wantKind Kind
		family   string
	}{
		{"an older release", one, "0.17.0", Older, ""},
		{"the held release", one, "0.18.0", Held, "v1"},
		{"a newer release", one, "9.0.0", Newer, ""},
		{"a later patch of the held release", one, "0.18.1", Held, "v1"},
		{"a later patch with more digits", one, "0.18.10", Held, "v1"},
		{"a later patch no integer holds", one, "0.18.99999999999999999999999", Held, "v1"},
		{"a later patch of the first of two held", two, "0.18.1", Held, "v1"},
		{"a patch before the first held", held(t, "0.18.1"), "0.18.0", Older, ""},
		{"a patch before the first held of its minor", held(t, "0.18.0", "0.20.1"), "0.20.0", Unknown, ""},
		{"a newer minor", one, "0.19.0", Newer, ""},
		{"the same minor of another major", one, "1.18.1", Newer, ""},
		{"a pre-release of a later patch", one, "0.18.1-rc.1", Unknown, ""},
		{"a build of a later patch", one, "0.18.1+build.1", Unknown, ""},
		{"the first release with more digits", one, "0.9.0", Older, ""},
		{"a newer minor that sorts after as text", held(t, "0.9.0"), "0.10.0", Newer, ""},
		{"a version between two held", two, "0.19.0", Unknown, ""},
		{"the second of two held", two, "0.20.0", Held, "v1"},
		{"a pre-release, which sorts above", one, "0.19.0-rc.1", Unknown, ""},
		{"a pre-release, which sorts below", one, "0.17.0-rc.1", Unknown, ""},
		{"a pre-release of the held release", one, "0.18.0-rc.1", Unknown, ""},
		{"a build of the held release", one, "0.18.0+build.1", Unknown, ""},
		{"a pre-release and a build", one, "9.0.0-rc.1+build.1", Unknown, ""},
		{"no semantic version", one, "latest", Unknown, ""},
		{"an empty version", one, "", Unknown, ""},
		{"a leading zero", one, "0.018.0", Unknown, ""},
		{"a v prefix", one, "v0.18.0", Unknown, ""},
		{"two parts", one, "0.18", Unknown, ""},
		{"a number no integer holds", one, "99999999999999999999999.0.0", Newer, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.c.Classify(tc.version)
			if got.Kind != tc.wantKind || got.Family != tc.family {
				t.Errorf("Classify(%q) = %+v, want kind %v and family %q", tc.version, got, tc.wantKind, tc.family)
			}
		})
	}

	t.Run("a platform that holds nothing reads nothing", func(t *testing.T) {
		empty, err := New(releasesFS(t, "v1"))
		if err != nil {
			t.Fatal(err)
		}
		if got := empty.Classify("0.18.0"); got.Kind != Unknown {
			t.Errorf("Classify = %+v, want unknown", got)
		}
		if first, last := empty.Range(); first != "" || last != "" {
			t.Errorf("Range = %q to %q, want none", first, last)
		}
	})
}

func TestIsVersionAcceptsSemanticVersionsOfAnyKind(t *testing.T) {
	for version, want := range map[string]bool{
		"0.18.0": true, "1.2.3": true, "0.19.0-rc.1": true, "0.18.0+build.1": true, "1.0.0-alpha.1+b": true,
		"latest": false, "": false, "1.2": false, "01.2.3": false, "1.2.3-": false, "1.2.3-01": false,
		"1.2.3 ": false, "1.2.3\n": false, strings.Repeat("1", 70) + ".0.0": false,
	} {
		if got := IsVersion(version); got != want {
			t.Errorf("IsVersion(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestAPathIsWrittenInQuorumsWords(t *testing.T) {
	cases := []struct {
		name     string
		location []string
		want     string
	}{
		{"an index and keys of a result", []string{"kept", "0", "votes", "0", "angle"}, "kept.0.votes.0.angle"},
		{"a profile id with a hyphen, kept whole", []string{"meta", "profiles", "best-practices", "failOn"}, "meta.profiles.best-practices.failOn"},
		{"a key of 64 characters, kept", []string{"meta", "calls", strings.Repeat("a", 64)}, "meta.calls." + strings.Repeat("a", 64)},
		{"a key of 65 characters", []string{"meta", "calls", strings.Repeat("a", 65)}, "meta.calls.*"},
		{"a key holding a space", []string{"meta", "calls", "my provider"}, "meta.calls.*"},
		{"a key holding a dot", []string{"meta", "calls", "a.b"}, "meta.calls.*"},
		{"a key holding a slash", []string{"meta", "calls", "a/b"}, "meta.calls.*"},
		{"a key holding a non-ASCII letter", []string{"meta", "calls", "caf" + string(rune(0xe9))}, "meta.calls.*"},
		{"a key holding a line break at its end", []string{"meta", "calls", "a\n"}, "meta.calls.*"},
		{"an empty key", []string{"meta", "calls", ""}, "meta.calls.*"},
		{"a key of dollar, underscore and hyphen", []string{"meta", "calls", "$a_b-c"}, "meta.calls.$a_b-c"},
		{"the document itself", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Path(tc.location); got != tc.want {
				t.Errorf("Path(%q) = %q, want %q", tc.location, got, tc.want)
			}
		})
	}
}

// decode reads a document as the upload does.
func decode(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func fixture(t *testing.T, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", name))
	if err != nil {
		t.Fatal(err)
	}
	return decode(t, data)
}

func TestEveryFixtureIsValidAgainstItsVendoredSchema(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join("..", "ingest", "testdata", "results", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("found no fixture: %v", err)
	}
	checked := 0
	for _, file := range files {
		name := filepath.Base(file)
		if name == "forged.json" || name == "older.json" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			doc := fixture(t, name)
			view := "full"
			if meta, _ := doc["meta"].(map[string]any); meta["view"] == "public" {
				view = "public"
			}
			// The fixtures are written as 0.18.0 writes them, which 0.19.0 and 0.20.0 only add optional fields to,
			// and 0.21.0, 0.21.1 and 0.22.0 leave as 0.20.0 has them.
			for _, version := range []string{"0.18.0", "0.19.0", "0.20.0", "0.21.0", "0.21.1", "0.22.0"} {
				if err := c.Validate(version, view, doc); err != nil {
					t.Errorf("the %s schema of %s refuses %s: %v", view, version, name, err)
				}
				if err := c.Check(version, view, doc); err != nil {
					t.Errorf("a cross-check of %s refuses %s: %v", version, name, err)
				}
			}
		})
		checked++
	}
	if checked < 4 {
		t.Errorf("checked %d fixtures, want minimal, public-view, judged and newer at least", checked)
	}
}

// withMeta is a fixture with a value put under its meta.
func withMeta(t *testing.T, name, key string, value any) map[string]any {
	t.Helper()
	doc := fixture(t, name)
	doc["meta"].(map[string]any)[key] = value
	return doc
}

func TestAFieldIsReadUnderTheReleaseThatAddsItAndRefusedUnderTheOneBefore(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	lane := map[string]any{"local": map[string]any{"limit": "auto", "start": 16.0, "lowest": 16.0, "highest": 16.0, "cuts": 0.0, "headers": false, "slots": 40.0}}
	budgets := map[string]any{"code-review": map[string]any{
		"research": map[string]any{"provider": "local", "findings": 8.0, "findingsWithoutThinking": 12.0, "maxFindings": 50.0},
		"lenses":   map[string]any{},
	}}
	budgetsKeyed := func(profile, lens string) map[string]any {
		return map[string]any{profile: map[string]any{
			"research": map[string]any{"provider": "local", "findings": 8.0, "findingsWithoutThinking": 12.0, "maxFindings": 50.0},
			"lenses":   map[string]any{lens: map[string]any{"provider": "local"}},
		}}
	}
	window := func(trained any) []any {
		entry := map[string]any{"provider": "local", "setting": "window", "from": "32768", "to": "8192", "cause": "loaded-window"}
		if trained != nil {
			entry["trained"] = trained
		}
		return []any{entry}
	}

	for _, tc := range []struct {
		name    string
		version string
		view    string
		doc     map[string]any
		valid   bool
	}{
		{"a lane's slots in a 0.19.0 public view", "0.19.0", "public", withMeta(t, "public-view.json", "concurrency", lane), true},
		{"a lane's slots in a 0.18.0 public view", "0.18.0", "public", withMeta(t, "public-view.json", "concurrency", lane), false},
		{"budgets in a 0.19.0 public view, which leaves them out", "0.19.0", "public", withMeta(t, "public-view.json", "budgets", budgets), false},
		{"budgets in a 0.19.0 result", "0.19.0", "full", withMeta(t, "minimal.json", "budgets", budgets), true},
		{"budgets in a 0.18.0 result, whose meta is closed", "0.18.0", "full", withMeta(t, "minimal.json", "budgets", budgets), false},
		{"a window that is a trained context in a 0.20.0 result", "0.20.0", "full", withMeta(t, "minimal.json", "adaptations", window(true)), true},
		{"a window that is a trained context in a 0.20.0 public view", "0.20.0", "public", withMeta(t, "public-view.json", "adaptations", window(true)), true},
		{"a window that is no trained context in a 0.20.0 result, which is never false", "0.20.0", "full", withMeta(t, "minimal.json", "adaptations", window(false)), false},
		{"a window that is a trained context in a 0.19.0 result, whose entry is closed", "0.19.0", "full", withMeta(t, "minimal.json", "adaptations", window(true)), false},
		{"a window that is a trained context in a 0.19.0 public view, whose entry is closed", "0.19.0", "public", withMeta(t, "public-view.json", "adaptations", window(true)), false},
		{"a profile and a lens of 4096 characters each in a 0.20.0 result", "0.20.0", "full", withMeta(t, "minimal.json", "budgets", budgetsKeyed(strings.Repeat("p", 4096), strings.Repeat("l", 4096))), true},
		{"a profile of 4097 characters in a 0.20.0 result", "0.20.0", "full", withMeta(t, "minimal.json", "budgets", budgetsKeyed(strings.Repeat("p", 4097), "real")), false},
		{"a lens of 4097 characters in a 0.20.0 result", "0.20.0", "full", withMeta(t, "minimal.json", "budgets", budgetsKeyed("code-review", strings.Repeat("l", 4097))), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := c.Validate(tc.version, tc.view, tc.doc)
			if tc.valid && err != nil {
				t.Errorf("the %s schema of %s refuses it: %v", tc.view, tc.version, err)
			}
			if !tc.valid && err == nil {
				t.Errorf("the %s schema of %s reads it, want a refusal", tc.view, tc.version)
			}
		})
	}
}

// A run's answer gives the tokens and the cost of a result's meta.usage, and says so absent from a public view:
// a public view's meta is closed and lists no usage. A release that adds it to the view makes that line false, and
// the pull request that vendors it fails here, until a person decides what the answer says of a public view's usage.
func TestNoHeldPublicViewAllowsUsage(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	usage := map[string]any{"inputTokens": 1.0, "outputTokens": 1.0}
	for _, version := range c.Versions() {
		t.Run(version, func(t *testing.T) {
			if err := c.Validate(version, "full", withMeta(t, "minimal.json", "usage", usage)); err != nil {
				t.Fatalf("the full schema of %s refuses a usage as quorum writes it, which leaves nothing to say of the view: %v", version, err)
			}
			if err := c.Validate(version, "public", fixture(t, "public-view.json")); err != nil {
				t.Fatalf("the public schema of %s refuses the public view fixture: %v", version, err)
			}
			if err := c.Validate(version, "public", withMeta(t, "public-view.json", "usage", usage)); err == nil {
				t.Errorf("the public view of %s allows meta.usage: a run's answer says its tokens and cost are absent from a "+
					"public view, which this release makes false", version)
			}
		})
	}
}

// A review runs at most 256 profiles of at most 256 lenses each, the bound of the settings record's
// maps, which quorum's reader holds meta.budgets to and no schema can state: so the bound is one
// of every release the platform reads, and no result an older one wrote is over it.
func TestMetaBudgetsHoldAtMost256ProfilesAndEachProfileAtMost256LensesInEveryRelease(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	profile := func(lenses int) map[string]any {
		held := make(map[string]any, lenses)
		for i := range lenses {
			held[fmt.Sprintf("l%d", i)] = map[string]any{"provider": "local"}
		}
		return map[string]any{
			"research": map[string]any{"provider": "local", "findings": 8.0, "findingsWithoutThinking": 12.0, "maxFindings": 50.0},
			"lenses":   held,
		}
	}
	profiles := func(n, lenses int) map[string]any {
		held := make(map[string]any, n)
		for i := range n {
			held[fmt.Sprintf("p%d", i)] = profile(lenses)
		}
		return held
	}

	for _, tc := range []struct {
		name    string
		budgets map[string]any
		path    string
	}{
		{"257 profiles", profiles(257, 0), "meta.budgets"},
		{"256 profiles", profiles(256, 0), ""},
		{"257 lenses of a profile", map[string]any{"code-review": profile(257)}, "meta.budgets.code-review.lenses"},
		{"256 lenses of a profile", map[string]any{"code-review": profile(256)}, ""},
		{"257 lenses of two profiles, the first by key named", map[string]any{"b": profile(257), "a": profile(257)}, "meta.budgets.a.lenses"},
		{"257 profiles of 257 lenses, the profiles named before their lenses", profiles(257, 257), "meta.budgets"},
	} {
		for _, version := range c.Versions() {
			t.Run(tc.name+" in a result of "+version, func(t *testing.T) {
				err := c.Check(version, "full", withMeta(t, "minimal.json", "budgets", tc.budgets))

				var refusal *ValidationError
				switch {
				case tc.path == "" && err != nil:
					t.Errorf("Check refuses what quorum writes: %v", err)
				case tc.path != "" && (!errors.As(err, &refusal) || refusal.Path != tc.path || refusal.Words != wordsEntries):
					t.Errorf("Check = %v, want a refusal at %s: %s", err, tc.path, wordsEntries)
				}
			})
		}
	}
}

func TestTheForgedFixtureIsRefusedAtTheFirstLeafInInstanceOrder(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	doc := fixture(t, "forged.json")

	err = c.Validate("0.18.0", "public", doc)

	var refusal *ValidationError
	if !errors.As(err, &refusal) {
		t.Fatalf("Validate = %v, want a *ValidationError", err)
	}
	// A result that says it is a view holds a vote's reasoning, a usage and the calls, which a view
	// drops. Its errors sit at kept.0.votes.0, at meta and at the verdicts of the lists: the first,
	// in instance order, is the one in the lists, before meta.
	if refusal.Path != "kept.0.votes.0" {
		t.Errorf("the refusal is at %q, want kept.0.votes.0", refusal.Path)
	}
	if refusal.Words != "" {
		t.Errorf("a schema's refusal carries words %q, which only a cross-check's do", refusal.Words)
	}
}

func TestAnIndexIsOrderedAsANumberAmongTheLeaves(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	doc := fixture(t, "minimal.json")
	kept := doc["kept"].([]any)
	for len(kept) < 11 {
		kept = append(kept, kept[0])
	}
	// Two wrong values: the verdict 2's line and the verdict 10's. The first in instance order is 2, which
	// text order would put after 10.
	kept[2] = withField(t, kept[2], "line", "two")
	kept[10] = withField(t, kept[10], "line", "ten")
	doc["kept"] = kept

	err = c.Validate("0.18.0", "full", doc)

	var refusal *ValidationError
	if !errors.As(err, &refusal) || refusal.Path != "kept.2.line" {
		t.Errorf("Validate = %v, want a refusal at kept.2.line", err)
	}
}

func TestSegmentsAreInOneOrderWhateverTheyHold(t *testing.T) {
	long := "123456789012345678901234567890"
	segments := []string{"9", "10", "1a", "a", "", "99", long, "-1", "-9223372036854775808", "9223372036854775807", "b", "01", "1"}

	// A strict order: no segment before itself, never both ways, and through a third whenever through two.
	for _, a := range segments {
		if compareSegments(a, a) != 0 {
			t.Errorf("%q is placed apart from itself", a)
		}
		for _, b := range segments {
			if ab, ba := compareSegments(a, b), compareSegments(b, a); a != b && (ab == 0 || (ab < 0) == (ba < 0)) {
				t.Errorf("%q and %q compare %d and %d, want one before the other", a, b, ab, ba)
			}
			for _, c := range segments {
				if compareSegments(a, b) < 0 && compareSegments(b, c) < 0 && compareSegments(a, c) >= 0 {
					t.Errorf("%q comes before %q and %q before %q, and %q does not come before %q", a, b, b, c, a, c)
				}
			}
		}
	}
	for _, pair := range [][2]string{{"9", "10"}, {"10", "1a"}, {"9", "1a"}, {"99", long}, {"9223372036854775807", long}, {"1", "-1"}} {
		if compareSegments(pair[0], pair[1]) >= 0 {
			t.Errorf("%q does not come before %q: an index of digits comes by its number, before any key of text", pair[0], pair[1])
		}
	}
}

func TestNewRefusesAFamilyTheCrossChecksDoNotRead(t *testing.T) {
	_, err := New(releasesFS(t, "v2", "0.18.0"))

	if err == nil || !strings.Contains(err.Error(), `the family "v2"`) {
		t.Errorf("New = %v, want a refusal that names the family no cross-check reads", err)
	}
}

func withField(t *testing.T, verdict any, field string, value any) map[string]any {
	t.Helper()
	copied := map[string]any{}
	for k, v := range verdict.(map[string]any) {
		copied[k] = v
	}
	copied[field] = value
	return copied
}

func TestValidateRefusesAVersionTheManifestDoesNotList(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate("9.0.0", "full", fixture(t, "minimal.json")); err == nil {
		t.Error("Validate read a release the platform does not hold")
	}
	if err := c.Check("9.0.0", "full", fixture(t, "minimal.json")); err == nil {
		t.Error("Check read a release the platform does not hold")
	}
}

func TestALaterPatchIsReadWithTheFilesOfTheLastPatchHeldBeforeIt(t *testing.T) {
	c := held(t, "0.18.0", "0.18.2", "0.20.1")
	for version, want := range map[string]string{
		"0.18.0": "0.18.0", "0.18.1": "0.18.0", "0.18.2": "0.18.2", "0.18.3": "0.18.2", "0.18.10": "0.18.2", "0.20.9": "0.20.1",
	} {
		r, _, err := c.schemaOf(version, "full")
		if err != nil {
			t.Errorf("quorum %s: %v, want it read with the files of %s", version, err, want)
		} else if r.version != want {
			t.Errorf("quorum %s is read with the files of %s, want those of %s", version, r.version, want)
		}
	}
	for _, version := range []string{"0.17.9", "0.19.0", "0.20.0", "0.21.0", "0.18.3-rc.1", "0.18.0+build.1", "latest"} {
		if r, _, err := c.schemaOf(version, "full"); err == nil {
			t.Errorf("quorum %s is read with the files of %s, want no release", version, r.version)
		}
	}
}

func TestVectorsAreTheReleasesFileAsVendored(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := c.Vectors("0.18.0")
	want, err := fs.ReadFile(embedded, "quorum/0.18.0/"+VectorsFile)
	if err != nil || !ok || string(got) != string(want) {
		t.Errorf("Vectors(0.18.0) = %d bytes, %v; want the %d bytes of the vendored file", len(got), ok, len(want))
	}
	if !strings.HasPrefix(string(got), "{\n  \"format\": \"quorum-inert-text/1\"") && !strings.Contains(string(got), "\"format\":") {
		t.Error("the vectors' file does not open with its format")
	}
	if _, ok := c.Vectors("9.0.0"); ok {
		t.Error("Vectors answered for a release the platform does not hold")
	}
}

func TestTheVersionsHeldAreOrderedBySemanticVersion(t *testing.T) {
	c := held(t, "0.10.0", "0.9.0", "1.0.0")
	if got := c.Versions(); !slices.Equal(got, []string{"0.9.0", "0.10.0", "1.0.0"}) {
		t.Errorf("Versions = %v, want them by precedence", got)
	}
	if first, last := c.Range(); first != "0.9.0" || last != "1.0.0" {
		t.Errorf("Range = %q to %q, want 0.9.0 to 1.0.0", first, last)
	}
}

func TestAKeyThatBreaksARecordsRuleIsPlacedAtTheRecord(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		edit func(doc map[string]any)
		want string
	}{
		{"a profile id of the wrong shape", func(d map[string]any) {
			profiles := d["meta"].(map[string]any)["profiles"].(map[string]any)
			profiles["Code Review"] = profiles["code-review"]
		}, "meta.profiles"},
		{"a stage that is none of the three", func(d map[string]any) {
			profile := d["meta"].(map[string]any)["profiles"].(map[string]any)["code-review"].(map[string]any)
			profile["stages"].(map[string]any)["nonsense"] = 1.0
		}, "meta.profiles.code-review.stages"},
		{"a kind of failure that is none", func(d map[string]any) {
			d["meta"].(map[string]any)["calls"] = map[string]any{"local": map[string]any{
				"model": "m", "served": []any{},
				"vote": map[string]any{
					"calls": 1.0, "failed": map[string]any{"nonsense": 1.0}, "stopped": 0.0, "retried": 0.0, "reused": 0.0,
					"usage": map[string]any{"inputTokens": 1.0, "outputTokens": 1.0}, "callMs": map[string]any{"total": 1.0, "longest": 1.0},
				},
			}}
		}, "meta.calls.local.vote.failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := fixture(t, "minimal.json")
			tc.edit(doc)

			err := c.Validate("0.18.0", "full", doc)

			var refusal *ValidationError
			if !errors.As(err, &refusal) || refusal.Path != tc.want {
				t.Errorf("Validate = %v, want a refusal at %s: the place the validator names for a key's rule is not the key's record", err, tc.want)
			}
		})
	}
}

func TestSpanSaysThatEveryLaterPatchOfTheLastReleaseIsRead(t *testing.T) {
	for _, tc := range []struct{ first, last, want string }{
		{"0.18.0", "0.22.0", "0.18.0 to 0.22.x"},
		{"0.18.0", "0.18.0", "0.18.0 to 0.18.x"},
		{"0.9.0", "10.11.12", "0.9.0 to 10.11.x"},
	} {
		if got := Span(tc.first, tc.last); got != tc.want {
			t.Errorf("Span(%q, %q) = %q, want %q", tc.first, tc.last, got, tc.want)
		}
	}
}
