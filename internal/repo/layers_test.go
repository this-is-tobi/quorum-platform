package repo

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The layers are what keeps a secret, a transaction and a vendored file each in the
// one package that answers for it. A slip, a second package reading the session key,
// a page's handler opening its own transaction, compiles and passes every other
// test, so the rules are read here from what the toolchain says each package
// imports and holds, one row per rule: a package that later joins a rule joins it by
// a row.

const module = "github.com/this-is-tobi/quorum-platform"

// goPackage is what go list says of a package of the module.
type goPackage struct {
	ImportPath string
	Dir        string
	Standard   bool
	GoFiles    []string
	Imports    []string
	Deps       []string
	EmbedFiles []string
}

// rel is the package's path in the module, as the rules name it: internal/store.
func (p goPackage) rel() string { return strings.TrimPrefix(p.ImportPath, module+"/") }

// layer is one rule of the Global Constraints' layers.
type layer struct {
	rule string
	// owners may do what the rule keeps every other package from doing; a package under
	// an owner's path is one of them.
	owners []string
	// binds, when set, are the packages the rule holds, in place of every package that
	// is not an owner.
	binds []string
	// breaks says what in a package breaks the rule, nothing when it holds.
	breaks func(t *testing.T, root string, p goPackage) []string
	// seenIn is a package in which breaks must find something, so that a rule which
	// reads nothing, through a typo or a field go list no longer fills, cannot pass.
	seenIn string
}

var layers = []layer{
	{
		rule:   "only internal/store opens a transaction: no other package imports the driver or database/sql",
		owners: []string{"internal/store", "internal/dbtest"},
		breaks: imports("github.com/jackc/pgx/", "database/sql"),
		seenIn: "internal/store",
	},
	{
		// internal/dbtest is the one owner of the rule above that is no door, and
		// internal/platformtest the one package that builds the platform for the tests on
		// it: what holds both to the tests is that no package's code imports them, but
		// platformtest's own, which imports dbtest.
		rule:   "internal/dbtest and internal/platformtest are the tests' alone: no package's code imports them",
		owners: []string{"internal/platformtest"},
		breaks: imports(module+"/internal/dbtest", module+"/internal/platformtest"),
		seenIn: "internal/platformtest",
	},
	{
		// The test provider has a command of its own, which CI builds and no release does
		// (Decision 39): the binary a release ships links no helper of the tests.
		rule:   "the platform's binary holds no helper of the tests: cmd/quorum-platform depends on neither internal/oidctest, internal/dbtest, internal/platformtest nor testing",
		binds:  []string{"cmd/quorum-platform"},
		breaks: dependsOn(module+"/internal/oidctest", module+"/internal/dbtest", module+"/internal/platformtest", "testing"),
		seenIn: "internal/oidctest/cmd/oidc-test-provider",
	},
	{
		// A CI job downloads and runs the runner with a token in its environment, so what it links is read in
		// full: the standard library, itself and the one package that shows a line as text.
		rule: "the runner links the standard library alone: cmd/quorum-runner, internal/runner and internal/inert depend on no package " +
			"but the standard library's and each other",
		binds:  []string{"cmd/quorum-runner", "internal/runner", "internal/inert"},
		breaks: dependsOnOutside(module+"/internal/runner", module+"/internal/inert"),
		seenIn: "internal/server",
	},
	{
		rule:   "only internal/authn seals what a session keeps: no other package imports crypto/cipher",
		owners: []string{"internal/authn"},
		breaks: imports("crypto/cipher"),
		seenIn: "internal/authn",
	},
	{
		// internal/config names them to check that each file is there, and reads neither;
		// internal/platformtest names them to hand authn.Load the tests' own secrets, files
		// held in memory, and no package's code imports it.
		rule:   "only internal/authn reads the session key and the client secret: no other package names their files",
		owners: []string{"internal/authn", "internal/config", "internal/platformtest"},
		breaks: names("ClientSecretFile", "SessionKeyFile"),
		seenIn: "internal/authn",
	},
	{
		// The owner embeds the releases it holds, which is how the rule is seen to read something.
		rule:   "only internal/contracts reads the vendored files: no other package embeds them or imports a package under it",
		owners: []string{"internal/contracts"},
		breaks: either(embeds("internal/contracts/"), imports(module+"/internal/contracts/")),
		seenIn: "internal/contracts",
	},
	{
		// The store holds the queries, which is how they are generated: what they are called by is the rule's. An entry
		// written round Append would be one whose keys nobody read, or that takes the chain's lock before the rows of its act.
		rule:   "only internal/audit writes to the audit trail: no other package names the queries that lock the chain and add an entry",
		owners: []string{"internal/audit", "internal/store"},
		breaks: names("LockAuditChain", "AppendAuditEntry"),
		seenIn: "internal/audit",
	},
	{
		// The server wires the hooks the sign-in and the API call, so that authz, which
		// reads a principal from authn, and members, which writes a role, are never what
		// authn or api depend on (PF1): a cycle, or a second way to decide access.
		rule:   "the packages authz and members stand on never depend on them: authn, api, problem and routes",
		binds:  []string{"internal/authn", "internal/api", "internal/problem", "internal/routes"},
		breaks: dependsOn(module+"/internal/authz", module+"/internal/members"),
		seenIn: "internal/server",
	},
	{
		// admin said the uploads read at once from ingest's constant: the server hands it over in its Source.
		rule:   "admin never imports ingest: the concurrency reaches it through its Source",
		binds:  []string{"internal/admin"},
		breaks: imports(module + "/internal/ingest"),
		seenIn: "internal/server",
	},
	{
		rule:   "internal/web reads no database: none of its dependencies is the store, the driver or database/sql",
		binds:  []string{"internal/web"},
		breaks: dependsOn(module+"/internal/store", "github.com/jackc/pgx/", "database/sql"),
		seenIn: "internal/server",
	},
}

func TestEveryPackageKeepsToItsLayer(t *testing.T) {
	root := repoRoot(t)
	packages := modulePackages(t, root)
	byPath := map[string]goPackage{}
	for _, p := range packages {
		byPath[p.rel()] = p
	}
	for _, want := range []string{"internal/store", "internal/authn", "internal/authz", "internal/members", "internal/web", "internal/server", "internal/platformtest"} {
		if _, found := byPath[want]; !found {
			t.Fatalf("go list names no package %s, which the rules read: is the list complete?", want)
		}
	}

	for _, l := range layers {
		t.Run(l.rule, func(t *testing.T) {
			// A rule that binds a package go list does not name binds nothing.
			for _, bound := range l.binds {
				if _, found := byPath[bound]; !found {
					t.Fatalf("go list names no package %s, which the rule binds", bound)
				}
			}
			if l.seenIn != "" {
				if len(l.breaks(t, root, byPath[l.seenIn])) == 0 {
					t.Fatalf("the rule finds nothing in %s, which does what it forbids: it reads nothing", l.seenIn)
				}
			}
			for _, p := range packages {
				if !l.holds(p.rel()) {
					continue
				}
				for _, found := range l.breaks(t, root, p) {
					t.Errorf("%s %s", p.rel(), found)
				}
			}
		})
	}
}

// holds says whether the rule binds the package.
func (l layer) holds(pkg string) bool {
	under := func(paths []string) bool {
		return slices.ContainsFunc(paths, func(path string) bool { return pkg == path || strings.HasPrefix(pkg, path+"/") })
	}
	if l.binds != nil {
		return under(l.binds)
	}
	return !under(l.owners)
}

// modulePackages is every package of the module the binaries and the tests are
// built from, as go list -deps names them.
func modulePackages(t *testing.T, root string) []goPackage {
	t.Helper()
	cmd := exec.Command("go", "list", "-deps", "-json=ImportPath,Dir,Standard,GoFiles,Imports,Deps,EmbedFiles", "./cmd/...", "./internal/...")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	var packages []goPackage
	decoder := json.NewDecoder(bytes.NewReader(out))
	for {
		var p goPackage
		if err := decoder.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("reading go list's answer: %v", err)
		}
		if !p.Standard && strings.HasPrefix(p.ImportPath, module+"/") {
			packages = append(packages, p)
		}
	}
	return packages
}

// matches says whether an import path is one a rule names: a pattern ending in a
// slash names every package under it, any other names itself and its subpackages.
func matches(path, pattern string) bool {
	if strings.HasSuffix(pattern, "/") {
		return strings.HasPrefix(path, pattern)
	}
	return path == pattern || strings.HasPrefix(path, pattern+"/")
}

func importsAny(paths []string, patterns []string, verb string) []string {
	var found []string
	for _, path := range paths {
		for _, pattern := range patterns {
			if matches(path, pattern) {
				found = append(found, verb+" "+path)
			}
		}
	}
	return found
}

func imports(patterns ...string) func(*testing.T, string, goPackage) []string {
	return func(_ *testing.T, _ string, p goPackage) []string { return importsAny(p.Imports, patterns, "imports") }
}

func dependsOn(patterns ...string) func(*testing.T, string, goPackage) []string {
	return func(_ *testing.T, _ string, p goPackage) []string { return importsAny(p.Deps, patterns, "depends on") }
}

// dependsOnOutside finds a dependency that is neither the standard library's, whose paths have no dot in their first
// element, nor one of the packages the rule allows.
func dependsOnOutside(allowed ...string) func(*testing.T, string, goPackage) []string {
	return func(_ *testing.T, _ string, p goPackage) []string {
		var found []string
		for _, path := range p.Deps {
			first, _, _ := strings.Cut(path, "/")
			if strings.Contains(first, ".") && !slices.Contains(allowed, path) {
				found = append(found, "depends on "+path)
			}
		}
		return found
	}
}

// embeds finds a file the package embeds under a directory of the repository.
func embeds(dir string) func(*testing.T, string, goPackage) []string {
	return func(t *testing.T, root string, p goPackage) []string {
		var found []string
		for _, file := range p.EmbedFiles {
			rel, err := filepath.Rel(root, filepath.Join(p.Dir, file))
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(filepath.ToSlash(rel), dir) {
				found = append(found, "embeds "+filepath.ToSlash(rel))
			}
		}
		return found
	}
}

// names finds an identifier in the package's code, its tests aside.
func names(identifiers ...string) func(*testing.T, string, goPackage) []string {
	return func(t *testing.T, _ string, p goPackage) []string {
		var found []string
		files := token.NewFileSet()
		for _, name := range p.GoFiles {
			file, err := parser.ParseFile(files, filepath.Join(p.Dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(node ast.Node) bool {
				if id, ok := node.(*ast.Ident); ok && slices.Contains(identifiers, id.Name) {
					found = append(found, "names "+id.Name+" at "+files.Position(id.Pos()).String())
				}
				return true
			})
		}
		return found
	}
}

func either(checks ...func(*testing.T, string, goPackage) []string) func(*testing.T, string, goPackage) []string {
	return func(t *testing.T, root string, p goPackage) []string {
		var found []string
		for _, check := range checks {
			found = append(found, check(t, root, p)...)
		}
		return found
	}
}
