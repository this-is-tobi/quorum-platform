package repo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The log names no person: it goes where the platform rules nothing, a collector many people read and which
// keeps it for years. What a person did is in the audit trail, by the platform's id. So no call that writes a
// line takes a person, nor a person's name, address or subject, and it is read here from the code, since a
// test that runs the platform sees the lines of what it ran.

// personal are the words that name a person, as a key of the log or as the name of a variable given to it.
var personal = []string{"name", "email", "subject", "person", "user", "principal"}

// namesNoPerson are the calls that use one of the words for something else, by their file and what they say.
var namesNoPerson = map[string]string{
	"internal/server/server.go: organization":                                        "the name is the organization's",
	"internal/oidctest/cmd/oidc-test-provider/main.go: a user the provider signs in": "the users are made up, of a provider no release ships",
}

func TestNoLogCallNamesAPerson(t *testing.T) {
	root := repoRoot(t)
	imports := exportsOf(t, root)
	allowed := map[string]bool{}
	read := map[string]int{}
	for _, p := range modulePackages(t, root) {
		fset := token.NewFileSet()
		var files []*ast.File
		for _, name := range p.GoFiles {
			file, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
		for _, call := range logCalls(t, imports, p.ImportPath, fset, files) {
			file, err := filepath.Rel(root, call.at.Filename)
			if err != nil {
				t.Fatal(err)
			}
			read[p.rel()]++
			if len(call.persons) == 0 {
				continue
			}
			key := filepath.ToSlash(file) + ": " + call.says
			if namesNoPerson[key] != "" {
				allowed[key] = true
				continue
			}
			t.Errorf("%s:%d logs %s: a line of the log names no person, whom the audit trail names by the platform's id", file, call.at.Line, strings.Join(call.persons, " and "))
		}
	}
	for key := range namesNoPerson {
		if !allowed[key] {
			t.Errorf("no log call is %q, or it uses none of the words: its exemption goes", key)
		}
	}
	// A reader that finds no call finds no person either.
	for _, pkg := range []string{"cmd/quorum-platform", "internal/authn", "internal/device", "internal/ingest", "internal/members", "internal/server", "internal/tokens"} {
		if read[pkg] == 0 {
			t.Errorf("no log call was read in %s, which logs", pkg)
		}
	}
}

func TestALogCallThatNamesAPersonIsSeen(t *testing.T) {
	imports := exportsOf(t, repoRoot(t))
	for name, c := range map[string]struct {
		body string
		want []string
	}{
		"nothing of a person":                {`log.Info("done", "id", p.ID.String(), "run", 7)`, nil},
		"the person whole":                   {`log.Info("done", "who", p)`, []string{"a person"}},
		"a pointer to the person":            {`log.Info("done", "who", &p)`, []string{"a person"}},
		"people":                             {`log.Info("done", "who", []authn.Principal{p})`, []string{"a person"}},
		"what holds a person":                {`log.Info("done", "act", struct{ By authn.Principal }{p})`, []string{"a person"}},
		"their name under another key":       {`log.Info("done", "who", p.Name)`, []string{"a person's Name"}},
		"their address in a text":            {`log.Warn(fmt.Sprintf("done by %s", p.Email))`, []string{"a person's Email"}},
		"their subject, with a context":      {`log.InfoContext(context.Background(), "done", "who", p.Subject)`, []string{"a person's Subject"}},
		"a key that names one":               {`log.Error("done", "Email", 7)`, []string{`"Email"`}},
		"a variable that holds a name":       {`name := p.Name; log.Info("done", "who", name)`, []string{"name"}},
		"an attribute":                       {`log.LogAttrs(context.Background(), slog.LevelInfo, "done", slog.String("who", p.Name))`, []string{"a person's Name"}},
		"a logger that carries it":           {`log.With("who", p.Name).Info("done")`, []string{"a person's Name"}},
		"the package's own logger":           {`slog.Info("done", "who", p.Name)`, []string{"a person's Name"}},
		"what a list was made of":            {`fields := []any{"who", p.Name}; log.Info("done", fields...)`, []string{"a person's Name"}},
		"what a list was added":              {`fields := []any{"id", 7}; fields = append(fields, "who", p.Email); log.Info("done", fields...)`, []string{"a person's Email"}},
		"what another function makes of one": {`log.Info("done", "who", fmt.Sprint(p))`, []string{"a person"}},
		"a name that is not logged":          {`_ = p.Name; fmt.Println(p.Email); log.Info("done", "id", p.ID.String())`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			source := "package example\nimport (\n\"context\"\n\"fmt\"\n\"log/slog\"\n\"" + module + "/internal/authn\"\n)\n" +
				"var _, _ = fmt.Sprint, context.Background\nfunc example(log *slog.Logger, p authn.Principal) {\n" + c.body + "\n}\n"
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "example.go", source, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, call := range logCalls(t, imports, "example", fset, []*ast.File{file}) {
				for _, person := range call.persons {
					if !slices.Contains(got, person) {
						got = append(got, person)
					}
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("%s\nnames %q, want %q", c.body, got, c.want)
			}
		})
	}
}

// logCall is one call of log/slog: where it is, the text it says, and what of a person it is given.
type logCall struct {
	at      token.Position
	says    string
	persons []string
}

// logCalls is every call of log/slog in a package's files.
func logCalls(t *testing.T, imports types.Importer, path string, fset *token.FileSet, files []*ast.File) []logCall {
	t.Helper()
	r := logReader{info: &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
	}, files: files}
	if _, err := (&types.Config{Importer: imports}).Check(path, fset, files, r.info); err != nil {
		t.Fatalf("reading the types of %s: %v", path, err)
	}
	var calls []logCall
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !r.logs(call) {
				return true
			}
			found := logCall{at: fset.Position(call.Pos())}
			for _, arg := range call.Args {
				if value := r.info.Types[arg].Value; value != nil && value.Kind() == constant.String && found.says == "" {
					found.says = constant.StringVal(value)
				}
				found.persons = append(found.persons, r.persons(arg, true)...)
			}
			if call.Ellipsis.IsValid() {
				found.persons = append(found.persons, r.listed(call.Args[len(call.Args)-1])...)
			}
			calls = append(calls, found)
			return true
		})
	}
	return calls
}

// logReader reads what the log calls of a package are given.
type logReader struct {
	info  *types.Info
	files []*ast.File
}

// logs says whether a call is one of log/slog's, a logger's or the package's own.
func (r logReader) logs(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	called, ok := r.info.Uses[selector.Sel].(*types.Func)
	return ok && called.Pkg() != nil && called.Pkg().Path() == "log/slog"
}

// persons is what an expression holds of a person. A value something else is read from is not held whole: the
// id of a person is none of what names them.
func (r logReader) persons(e ast.Node, whole bool) []string {
	if value, ok := e.(ast.Expr); ok && whole && !r.info.Types[value].IsType() && isPerson(r.info.TypeOf(value), nil) {
		return []string{"a person"}
	}
	switch e := e.(type) {
	case *ast.Ident:
		if whole && slices.Contains(personal, strings.ToLower(e.Name)) {
			return []string{e.Name}
		}
		return nil
	case *ast.BasicLit:
		if slices.Contains(personal, strings.ToLower(strings.Trim(e.Value, "\"`"))) {
			return []string{e.Value}
		}
		return nil
	case *ast.SelectorExpr:
		if field := r.info.Selections[e]; field != nil && field.Kind() == types.FieldVal {
			switch name := e.Sel.Name; {
			case name == "Email" || name == "Subject", name == "Name" && isPerson(field.Recv(), nil):
				return []string{"a person's " + name}
			}
		}
		return r.persons(e.X, false)
	}
	var found []string
	ast.Inspect(e, func(n ast.Node) bool {
		if n == nil || n == e {
			return n != nil
		}
		called, ok := e.(*ast.CallExpr)
		found = append(found, r.persons(n, !ok || n != called.Fun)...)
		return false
	})
	return found
}

// listed is what the list a call is spread from was given of a person, wherever the code sets it.
func (r logReader) listed(list ast.Expr) []string {
	name, ok := list.(*ast.Ident)
	if !ok {
		return nil
	}
	var found []string
	for _, file := range r.files {
		ast.Inspect(file, func(n ast.Node) bool {
			set, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for i, to := range set.Lhs {
				if to, ok := to.(*ast.Ident); ok && i < len(set.Rhs) && r.info.ObjectOf(to) == r.info.ObjectOf(name) {
					found = append(found, r.persons(set.Rhs[i], true)...)
				}
			}
			return true
		})
	}
	return found
}

// isPerson says whether a value of the type holds an address, which of the platform's types a person's do.
func isPerson(t types.Type, seen []types.Type) bool {
	if t == nil || slices.Contains(seen, t) {
		return false
	}
	seen = append(seen, t)
	switch t := t.Underlying().(type) {
	case *types.Pointer:
		return isPerson(t.Elem(), seen)
	case *types.Slice:
		return isPerson(t.Elem(), seen)
	case *types.Array:
		return isPerson(t.Elem(), seen)
	case *types.Map:
		return isPerson(t.Key(), seen) || isPerson(t.Elem(), seen)
	case *types.Struct:
		for field := range t.Fields() {
			if field.Name() == "Email" || isPerson(field.Type(), seen) {
				return true
			}
		}
	}
	return false
}

// exportsOf reads the packages the module is built from as the compiler wrote them, so that a call is read
// with the types of what it is given.
func exportsOf(t *testing.T, root string) types.Importer {
	t.Helper()
	cmd := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Export", "./cmd/...", "./internal/...")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -export: %v\n%s", err, stderr.String())
	}
	files := map[string]string{}
	for decoder := json.NewDecoder(bytes.NewReader(out)); ; {
		var p struct{ ImportPath, Export string }
		if err := decoder.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("reading go list's answer: %v", err)
		}
		files[p.ImportPath] = p.Export
	}
	return importer.ForCompiler(token.NewFileSet(), "gc", func(path string) (io.ReadCloser, error) {
		if files[path] == "" {
			return nil, fmt.Errorf("go list names no compiled %s", path)
		}
		return os.Open(files[path])
	})
}
