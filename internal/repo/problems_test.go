package repo

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The API page's table of problems is what a person who fixes a client reads, and the title a code
// sends is what the web app shows, so the two must not drift. Each call of problem.New and of the
// token service's OAuthProblem that names its code and its title in the code is read, and the
// code's row in the table must hold that title.
//
// A title is held when a title of the row, one of the code spans of its cell, reads as it does:
// in the row, each <...> stands for any text, as in `<slug> is archived: it takes no new result.`;
// in the code, a part that is computed, such as the slug, stands for any text too, so that the
// words around it are what is compared.
func TestTheProblemsTableHoldsEachTitleTheCodeSends(t *testing.T) {
	for _, tc := range []struct {
		name, row string
		code      string
		title     string
		want      []string
	}{
		{"a title the row holds as it is written", "| `a.b` | 404 | `No such thing.` |", "a.b", "No such thing.", nil},
		{"a title that differs by a word", "| `a.b` | 404 | `No such thing.` |", "a.b", "No such project.", []string{`holds ["No such thing."]`}},
		{"a title the row writes as a template", "| `request.invalid` | 400 or 422 | `The request is not valid: <where and why>.` |", "request.invalid", "The request is not valid: body: at least one.", nil},
		{"a template whose words around the hole differ", "| `a.b` | 422 | `The request is not valid: <where and why>.` |", "a.b", "The request is not right: body: at least one.", []string{`holds ["The request is not valid: <where and why>."]`}},
		{"a title with a computed part", "| `project.archived` | 409 | `<slug> is archived: it takes no new result.` |", "project.archived", computed + " is archived: it takes no new result.", nil},
		{"a title with a computed part whose words differ", "| `project.archived` | 409 | `<slug> is archived: it takes no new result.` |", "project.archived", computed + " is closed: it takes no new result.", []string{`holds ["<slug> is archived: it takes no new result."]`}},
		{"a title the row gives after a first one", "| `a.b` | 429 | `One.`, or, from a source, `Two.`, with `Retry-After` |", "a.b", "Two.", nil},
		{"a title no alternative of the row holds", "| `a.b` | 429 | `One.`, or, from a source, `Two.` |", "a.b", "Three.", []string{`holds ["One." "Two."]`}},
		{"a code the table has no row for", "| `a.b` | 404 | `No such thing.` |", "c.d", "No such thing.", []string{`"c.d" has no row`}},
	} {
		page := "| Code | Status | Title |\n| --- | --- | --- |\n" + tc.row + "\n"
		got := titleProblems(page, []titleCall{{"x.go:1", tc.code, tc.title}})
		if len(got) != len(tc.want) {
			t.Errorf("%s: titleProblems = %q, want %d problem(s)", tc.name, got, len(tc.want))
			continue
		}
		for i, want := range tc.want {
			if !strings.Contains(got[i], want) {
				t.Errorf("%s: titleProblems = %q, want it to hold %s", tc.name, got[i], want)
			}
		}
	}

	for _, tc := range []struct {
		name, source string
		want         []titleCall
	}{
		{"a title and a code that are literals", `package p
func f() { problem.New(404, "a.b", "No such thing.") }`, []titleCall{{"x.go:2", "a.b", "No such thing."}}},
		{"a title written on two lines", `package p
func f() {
	problem.New(404, "a.b", "One, "+
		"two.")
}`, []titleCall{{"x.go:3", "a.b", "One, two."}}},
		{"a title with a part the code computes", `package p
func f() { problem.New(409, "a.b", slug+" is archived.") }`, []titleCall{{"x.go:2", "a.b", computed + " is archived."}}},
		{"a title written with Sprintf", `package p
func f() { problem.New(409, "a.b", fmt.Sprintf("At most %d of %s.", n, m)) }`, []titleCall{{"x.go:2", "a.b", "At most " + computed + " of " + computed + "."}}},
		{"a code that is a constant of the package", `package p
const codeEnded = "a.b"
func f() { problem.New(401, codeEnded, "Over.") }`, []titleCall{{"x.go:3", "a.b", "Over."}}},
		{"a code the code computes", `package p
func f() { problem.New(401, code, "Over.") }`, nil},
		{"a problem with no title, which Huma asks for to learn the type", `package p
func f() { problem.New(0, "a.b", "") }`, nil},
		{"the token service's problem", `package p
func f() { OAuthProblem(400, "a.b", "invalid_request", "Over.") }`, []titleCall{{"x.go:2", "a.b", "Over."}}},
		{"the token service's problem, called from another package", `package p
func f() { tokens.OAuthProblem(400, "a.b", "invalid_request", "Over.") }`, []titleCall{{"x.go:2", "a.b", "Over."}}},
		{"a call that is another's", `package p
func f() { other.New(400, "a.b", "Over.") }`, nil},
	} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "x.go", tc.source, 0)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := titleCallsOf(fset, file, packageConstants([]*ast.File{file}), "x.go")
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: titleCallsOf = %v, want %v", tc.name, got, tc.want)
		}
	}

	root := repoRoot(t)
	calls := titleCallsUnder(t, root, "internal")
	if len(calls) == 0 {
		t.Fatal("found no problem.New call under internal, which cannot be right")
	}
	for _, problem := range titleProblems(readFile(t, root, "docs/95-reference/10-api.md"), calls) {
		t.Error(problem)
	}
}

// computed stands for a part of a title that the code computes, such as a project's slug, and is
// never in a title as it is sent.
const computed = "\x00"

// titleCall is a place that sends a problem: where it is, its code and its title as the code
// writes it.
type titleCall struct{ where, code, title string }

var problemRow = regexp.MustCompile("^\\|\\s*`([a-z][a-z.-]*)`\\s*\\|[^|]*\\|(.*)\\|\\s*$")

var codeSpan = regexp.MustCompile("`([^`]+)`")

var printfVerb = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z]`)

// titleProblems are the calls whose code has no row in the page's table, or whose row holds no
// title that reads as the call's, each with both strings.
func titleProblems(page string, calls []titleCall) []string {
	rows := map[string][]string{}
	for _, line := range strings.Split(page, "\n") {
		if m := problemRow.FindStringSubmatch(line); m != nil {
			for _, span := range codeSpan.FindAllStringSubmatch(m[2], -1) {
				rows[m[1]] = append(rows[m[1]], span[1])
			}
		}
	}
	var problems []string
	for _, call := range calls {
		titles, ok := rows[call.code]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%s: %q has no row in the table of problems", call.where, call.code))
		case !slices.ContainsFunc(titles, func(row string) bool { return rowHolds(row, call.title) }):
			problems = append(problems, fmt.Sprintf("%s: %q sends %q, and its row of the table of problems holds %q", call.where, call.code, strings.ReplaceAll(call.title, computed, "<computed>"), titles))
		}
	}
	return problems
}

// rowHolds says whether a title of a row reads as the title the code sends: the row's <...> stand
// for any text, and so do the parts of the title that the code computes.
func rowHolds(row, title string) bool {
	return anchored(row, `<[^>]*>`, ".*").MatchString(title) || anchored(title, computed, ".*").MatchString(row)
}

// anchored is a pattern of the whole text, each match of hole in it replaced by with.
func anchored(text, hole, with string) *regexp.Regexp {
	var out strings.Builder
	out.WriteString(`(?s)^`)
	for i, part := range regexp.MustCompile(hole).Split(text, -1) {
		if i > 0 {
			out.WriteString(with)
		}
		out.WriteString(regexp.QuoteMeta(part))
	}
	out.WriteString(`$`)
	return regexp.MustCompile(out.String())
}

// titleCallsUnder reads every Go file of dir that is not a test, by its syntax, and returns each
// call that sends a problem with a code and a title it can read.
func titleCallsUnder(t *testing.T, root, dir string) []titleCall {
	t.Helper()
	fset := token.NewFileSet()
	packages := map[string][]*ast.File{}
	err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(fset, path, source, 0)
		if err != nil {
			return err
		}
		packages[filepath.Dir(path)] = append(packages[filepath.Dir(path)], file)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var calls []titleCall
	for _, files := range packages {
		consts := packageConstants(files)
		for _, file := range files {
			rel, err := filepath.Rel(root, fset.Position(file.Pos()).Filename)
			if err != nil {
				t.Fatal(err)
			}
			calls = append(calls, titleCallsOf(fset, file, consts, filepath.ToSlash(rel))...)
		}
	}
	slices.SortFunc(calls, func(a, b titleCall) int { return strings.Compare(a.where, b.where) })
	return calls
}

// packageConstants are the string constants a package declares, so that a code kept in one is read.
func packageConstants(files []*ast.File) map[string]string {
	consts := map[string]string{}
	for _, file := range files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) != len(value.Values) {
					continue
				}
				for i, name := range value.Names {
					if text, ok := stringOf(value.Values[i], nil); ok {
						consts[name.Name] = text
					}
				}
			}
		}
	}
	return consts
}

// titleCallsOf are the calls of a file that send a problem with a code the file's package fixes
// and a title that is not empty: problem.New(status, code, title) and OAuthProblem(status, code,
// oauthError, title), which another package calls as tokens.OAuthProblem.
func titleCallsOf(fset *token.FileSet, file *ast.File, consts map[string]string, name string) []titleCall {
	var calls []titleCall
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		var title ast.Expr
		switch fun := call.Fun.(type) {
		case *ast.SelectorExpr:
			if pkg, ok := fun.X.(*ast.Ident); ok && pkg.Name == "problem" && fun.Sel.Name == "New" && len(call.Args) == 3 {
				title = call.Args[2]
			}
			if fun.Sel.Name == "OAuthProblem" && len(call.Args) == 4 {
				title = call.Args[3]
			}
		case *ast.Ident:
			if fun.Name == "OAuthProblem" && len(call.Args) == 4 {
				title = call.Args[3]
			}
		}
		if title == nil {
			return true
		}
		code, ok := stringOf(call.Args[1], consts)
		text, _ := stringOf(title, consts)
		if !ok || strings.Trim(text, computed) == "" {
			return true
		}
		calls = append(calls, titleCall{fmt.Sprintf("%s:%d", name, fset.Position(call.Pos()).Line), code, text})
		return true
	})
	return calls
}

// stringOf reads an expression as the text it writes: a string, a constant of the package, a
// concatenation, or a Sprintf of a string. Whatever else is in it is computed, and is written as
// that; ok says that the whole of it is text.
func stringOf(e ast.Expr, consts map[string]string) (text string, ok bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			if s, err := strconv.Unquote(e.Value); err == nil {
				return s, true
			}
		}
	case *ast.ParenExpr:
		return stringOf(e.X, consts)
	case *ast.Ident:
		if s, found := consts[e.Name]; found {
			return s, true
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD {
			left, leftOK := stringOf(e.X, consts)
			right, rightOK := stringOf(e.Y, consts)
			return left + right, leftOK && rightOK
		}
	case *ast.CallExpr:
		if sel, isSel := e.Fun.(*ast.SelectorExpr); isSel && sel.Sel.Name == "Sprintf" && len(e.Args) > 0 {
			if format, formatOK := stringOf(e.Args[0], consts); formatOK {
				return printfVerb.ReplaceAllString(format, computed), false
			}
		}
	}
	return computed, false
}
