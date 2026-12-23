// Package contracts is what the platform reads of quorum's contracts: the JSON Schemas of a
// result and of its public view, and the vectors of the inert text, of each quorum release it
// holds, vendored under quorum/<version>/ with the SHA-256 of each file in a manifest.
//
// The files are embedded in the binary, checked against the manifest when the platform
// starts, and compiled once. Nothing is fetched while the server runs, and nothing here imports
// quorum's code: a result is read with the files of the release its meta.version names, or of the
// last patch held before it, and with the cross-checks of that release's family, which the schemas
// cannot hold.
//
// This is the only package that reads the vendored files; the layers test says so.
package contracts

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The files of a release the platform reads.
const (
	ResultSchema     = "result.schema.json"
	PublicViewSchema = "public-view.schema.json"
	VectorsFile      = "inert-text.vectors.json"
	// PanelSuiteSchema is what quorum bench reads a suite of labelled findings by. The platform writes suites and reads none, so the
	// newest release's is the one it needs, and a release held from before it wrote any has none.
	PanelSuiteSchema = "panel-suite.schema.json"
)

// Files are the names of the files each release held has, which its results are read with, and Vendored of those a release is
// vendored with.
var (
	Files    = []string{ResultSchema, PublicViewSchema, VectorsFile}
	Vendored = append(slices.Clone(Files), PanelSuiteSchema)
)

// embedded is every release vendored and the manifest that lists them.
//
//go:embed quorum
var embedded embed.FS

// Manifest lists the releases vendored, each with the SHA-256 of each of its files and its
// family.
type Manifest struct {
	Versions []Entry `json:"versions"`
}

// Entry is one release of the manifest. Its family is the set of releases whose results one
// adapter reads: a release that changes the result's shape in a way the family cannot read gets
// a new one.
type Entry struct {
	Version string            `json:"version"`
	Family  string            `json:"family"`
	Files   map[string]string `json:"files"`
}

// release is one release as the platform holds it.
type release struct {
	version string
	family  string
	// schemas are the compiled schemas of a result, by view: full and public.
	schemas map[string]*jsonschema.Schema
	// lengths are the sites of each view's schema that bound a string, which the cross-checks
	// count in UTF-16 units.
	lengths map[string][]lengthSite
	vectors []byte
	// suite is the compiled schema of a panel suite, nil for a release held without it.
	suite *jsonschema.Schema
}

// Contracts are the releases the platform holds, in order of their versions. It is read-only once
// made, and safe for any number of goroutines.
type Contracts struct {
	releases  []*release
	byVersion map[string]*release
}

var (
	loadOnce sync.Once
	loaded   *Contracts
	loadErr  error
)

// Load is the releases vendored in the binary: the embedded manifest, each file's digest checked
// against it, each schema compiled. It does this once, and answers the same Contracts after.
func Load() (*Contracts, error) {
	loadOnce.Do(func() {
		root, err := fs.Sub(embedded, "quorum")
		if err != nil {
			loadErr = err
			return
		}
		loaded, loadErr = New(root)
	})
	return loaded, loadErr
}

// manifestName is the file at the root of a vendored tree that lists its releases.
const manifestName = "manifest.json"

// New reads the releases a tree holds: manifest.json at its root, and <version>/<file> for each
// file of each release the manifest lists. It refuses a manifest that lists what the platform
// cannot read, a version twice, a pre-release or a build, a family none or one it has no
// cross-checks for, a file missing or one more than a release is vendored with, and a file whose
// SHA-256 is not the manifest's.
func New(root fs.FS) (*Contracts, error) {
	raw, err := fs.ReadFile(root, manifestName)
	if err != nil {
		return nil, fmt.Errorf("contracts: %w", err)
	}
	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("contracts: the manifest is no manifest: %w", err)
	}

	c := &Contracts{byVersion: map[string]*release{}}
	for _, entry := range manifest.Versions {
		r, err := readRelease(root, entry)
		if err != nil {
			return nil, fmt.Errorf("contracts: quorum %s: %w", entry.Version, err)
		}
		if _, twice := c.byVersion[entry.Version]; twice {
			return nil, fmt.Errorf("contracts: quorum %s is listed twice", entry.Version)
		}
		c.byVersion[entry.Version] = r
		c.releases = append(c.releases, r)
	}
	slices.SortFunc(c.releases, func(a, b *release) int { return Compare(a.version, b.version) })
	return c, nil
}

func readRelease(root fs.FS, entry Entry) (*release, error) {
	v, ok := parse(entry.Version)
	if !ok || v.extra {
		return nil, errors.New("is no release version: a manifest lists a semantic version with no pre-release or build part")
	}
	if entry.Family == "" {
		return nil, errors.New("has no family")
	}
	if _, known := families[entry.Family]; !known {
		return nil, fmt.Errorf("is of the family %q, whose results no cross-check of this platform reads", entry.Family)
	}
	for _, name := range Files {
		if _, listed := entry.Files[name]; !listed {
			return nil, fmt.Errorf("does not list %s", name)
		}
	}
	contents := map[string][]byte{}
	for _, name := range slices.Sorted(maps.Keys(entry.Files)) {
		want := entry.Files[name]
		if !slices.Contains(Vendored, name) {
			return nil, fmt.Errorf("lists %q, which is none of %v", name, Vendored)
		}
		if len(want) != 64 {
			return nil, fmt.Errorf("lists %s with a digest of %d characters, want 64", name, len(want))
		}
		content, err := fs.ReadFile(root, path.Join(entry.Version, name))
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(content)
		if hex.EncodeToString(sum[:]) != want {
			return nil, fmt.Errorf("%s does not match the manifest's digest", name)
		}
		contents[name] = content
	}

	r := &release{version: entry.Version, family: entry.Family, vectors: contents[VectorsFile],
		schemas: map[string]*jsonschema.Schema{}, lengths: map[string][]lengthSite{}}
	for view, name := range map[string]string{"full": ResultSchema, "public": PublicViewSchema} {
		schema, sites, err := compile(entry.Version, name, contents[name])
		if err != nil {
			return nil, err
		}
		r.schemas[view], r.lengths[view] = schema, sites
	}
	if suite, listed := contents[PanelSuiteSchema]; listed {
		var err error
		if r.suite, _, err = compile(entry.Version, PanelSuiteSchema, suite); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// noLoader refuses every address: the schemas are self-contained, so one that names another
// resource is one the platform does not read, and nothing is ever fetched.
type noLoader struct{}

func (noLoader) Load(url string) (any, error) {
	return nil, fmt.Errorf("a schema refers to %s: the contracts are read from what is vendored alone", url)
}

func compile(version, name string, content []byte) (*jsonschema.Schema, []lengthSite, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	if err != nil {
		return nil, nil, fmt.Errorf("%s is no JSON: %w", name, err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft7)
	compiler.UseLoader(noLoader{})
	url := "quorum:///" + version + "/" + name
	if err := compiler.AddResource(url, doc); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", name, err)
	}
	schema, err := compiler.Compile(url)
	if err != nil {
		return nil, nil, fmt.Errorf("%s does not compile: %w", name, err)
	}
	return schema, lengthSitesOf(doc), nil
}

// Versions are the releases held, oldest first.
func (c *Contracts) Versions() []string {
	versions := make([]string, len(c.releases))
	for i, r := range c.releases {
		versions[i] = r.version
	}
	return versions
}

// Range is the first release held and the last, empty when none is.
func (c *Contracts) Range() (first, last string) {
	if c == nil || len(c.releases) == 0 {
		return "", ""
	}
	return c.releases[0].version, c.releases[len(c.releases)-1].version
}

// Span writes the releases from first to last as the platform says them wherever it states what it reads, `0.18.0 to
// 0.22.x`: the last by its minor, since every later patch of it is read too.
func Span(first, last string) string {
	v, _ := parse(last)
	return first + " to " + v.major + "." + v.minor + ".x"
}

// Vectors is the inert-text vectors of a release held, as vendored.
func (c *Contracts) Vectors(version string) ([]byte, bool) {
	r, ok := c.byVersion[version]
	if !ok {
		return nil, false
	}
	return r.vectors, true
}
