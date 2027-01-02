package repo

import (
	"bytes"
	"fmt"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/this-is-tobi/quorum-platform/internal/config"
)

// The docs are read as tracks, and prose rots in ways nothing else here
// catches: `make ci` never opens a markdown file, the site generator resolves
// paths at publish time on someone else's machine, and a reader who follows a
// dead link gets a 404 that nobody sees. These tests read the README and
// docs/ the way a reader's tools do, and hold what a page promises.

const startTitle = "# Quorum platform :bar_chart:"

// pages is every documentation page a link can start from or lead to: the
// README, and the docs tree at whatever depth it has.
func pages(t *testing.T, root string) []string {
	t.Helper()
	found := []string{"README.md"}
	err := filepath.WalkDir(filepath.Join(root, "docs"), func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(file, ".md") {
			rel, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			found = append(found, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking docs/: %v", err)
	}
	if len(found) < 2 {
		t.Fatal("found no markdown under docs/, which cannot be right")
	}
	return found
}

// prose is a page's lines with the fenced code left out: a link or a heading
// inside a fence is an example of one, not one.
func prose(body string) []string {
	var lines []string
	fenced := false
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
			continue
		}
		if !fenced {
			lines = append(lines, line)
		}
	}
	return lines
}

var (
	link    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	heading = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*$`)
)

// A link to a heading is written once and read in two places that disagree
// about what the heading is called: GitHub, where the README and the repository
// browser render the pages, and the docs site, which slugs punctuation another
// way. So an anchor has to land under both rules, and a heading with a
// character the two read differently is reworded rather than linked.
func TestEveryRelativeLinkResolves(t *testing.T) {
	root := repoRoot(t)

	type anchors struct{ github, site map[string]bool }
	headings := map[string]anchors{}
	for _, page := range pages(t, root) {
		own := anchors{map[string]bool{}, map[string]bool{}}
		for _, line := range prose(readFile(t, root, page)) {
			if m := heading.FindStringSubmatch(line); m != nil {
				text := headingText(m[1])
				own.github[githubSlug(text)] = true
				own.site[siteSlug(text)] = true
			}
		}
		headings[page] = own
	}

	checked := 0
	for _, page := range pages(t, root) {
		for _, line := range prose(readFile(t, root, page)) {
			for _, m := range link.FindAllStringSubmatch(line, -1) {
				target, anchor, _ := strings.Cut(m[1], "#")
				if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
					continue
				}
				resolved := page
				if target != "" {
					resolved = path.Join(path.Dir(page), target)
				}
				checked++
				own, isPage := headings[resolved]
				if !isPage && !fileExists(root, resolved) {
					t.Errorf("%s links to %s, which does not exist (resolves to %s)", page, m[1], resolved)
					continue
				}
				if anchor == "" || !isPage {
					continue
				}
				switch {
				case !own.github[anchor] && !own.site[anchor]:
					t.Errorf("%s links to %s, and %s has no heading with that anchor", page, m[1], resolved)
				case !own.github[anchor]:
					t.Errorf("%s links to %s, which only the docs site resolves; GitHub does not", page, m[1])
				case !own.site[anchor]:
					t.Errorf("%s links to %s, which only GitHub resolves; reword the heading so it has "+
						"no punctuation the two slug differently", page, m[1])
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("found no link in the docs, which cannot be right: has the link syntax moved?")
	}
}

func fileExists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

// headingText is a heading as a slugger reads it: link text kept, images and
// tags dropped, the backticks around code taken off.
func headingText(h string) string {
	h = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`).ReplaceAllString(h, "")
	h = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`).ReplaceAllString(h, "$1")
	h = regexp.MustCompile(`<[^>]+>`).ReplaceAllString(h, "")
	return strings.TrimSpace(strings.ReplaceAll(h, "`", ""))
}

// githubSlug keeps letters, digits, underscores and hyphens, lower-cased, and
// turns each space into a hyphen.
func githubSlug(h string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(h) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// siteSlug is the docs site's: every run of white space or punctuation from its
// list becomes one hyphen, none left at either end, and a leading digit gets an
// underscore. The four curly quotes are named by code point, since a reader
// cannot tell them from the straight ones in the source.
func siteSlug(h string) string {
	curly := string([]rune{0x201c, 0x201d, 0x2018, 0x2019})
	special := regexp.MustCompile("[\\s~`!@#$%^&*()\\-_+=\\[\\]{}|\\\\;:\"'" + curly + "<>,.?/]+")
	s := strings.Trim(special.ReplaceAllString(h, "-"), "-")
	if s != "" && s[0] >= '0' && s[0] <= '9' {
		s = "_" + s
	}
	return strings.ToLower(s)
}

// The README is the front door the repository shows, and its table of contents
// is how a reader who does not start at the introduction finds a page at all.
// A page added to docs/ and left out of it is reached only by a reader who
// happens to follow the Next before it.
func TestEveryPageIsInTheReadmesTableOfContents(t *testing.T) {
	root := repoRoot(t)
	readme := readFile(t, root, "README.md")
	for _, page := range pages(t, root) {
		if page != "README.md" && !strings.Contains(readme, "(./"+page+")") {
			t.Errorf("README.md's table of contents has no line for %s", page)
		}
	}
}

// The docs are read as tracks, and a track is only a track if every page says
// which one comes after it. Each page therefore ends with one Next: a single
// link, in the last section of the page. Anything else a page wants to point at
// goes under Related. The start page is where tracks begin, and the reference
// pages are looked things up in, not read on from.
func TestEveryPageButTheStartAndTheReferenceEndsWithNext(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		ok         bool
	}{
		{"one link under Next", "# A\n\n## Next\n\n[B](./b.md)\n", true},
		{"no Next", "# A\n\ntext\n", false},
		{"a section after Next", "# A\n\n## Next\n\n[B](./b.md)\n\n## Related\n\n[C](./c.md)\n", false},
		{"two links under Next", "# A\n\n## Next\n\n[B](./b.md) and [C](./c.md)\n", false},
		{"no link under Next", "# A\n\n## Next\n\nthe next page\n", false},
	} {
		if got := nextProblem(tc.body) == ""; got != tc.ok {
			t.Errorf("%s: nextProblem(%q) = %q, want ok = %v", tc.name, tc.body, nextProblem(tc.body), tc.ok)
		}
	}

	root := repoRoot(t)
	for _, page := range pages(t, root) {
		if page == "README.md" || page == "docs/01-readme.md" || strings.HasPrefix(page, "docs/95-reference/") {
			continue
		}
		if problem := nextProblem(readFile(t, root, page)); problem != "" {
			t.Errorf("%s %s", page, problem)
		}
	}
}

// nextProblem is what is wrong with a page's ending, or the empty string.
func nextProblem(body string) string {
	_, after, ok := strings.Cut(body, "\n## Next\n")
	if !ok {
		return "has no Next section; every page ends by naming the one that follows it"
	}
	if strings.Contains(after, "\n## ") {
		return "has a section after Next; Next is the last thing on a page"
	}
	if n := len(link.FindAllString(after, -1)); n != 1 {
		return fmt.Sprintf("has %d links under Next; a page names one Next and keeps the rest under Related", n)
	}
	return ""
}

// A bidi override reorders how a line displays without changing what a reader's
// tools see, a zero-width character makes two words that look identical
// different, and a character chosen to draw as nothing carries bytes no
// reviewer reads. None is caught by reading the rendered text, so each page is
// read for them.
func TestNoPageHoldsAHiddenCharacter(t *testing.T) {
	for _, r := range []rune{0x202e, 0x2066, 0x200b, 0x200d, 0xfeff, 0xfe0f, 0xe0041, 0x3164, 0x2800, 0xa0, 0x2028, 0x07} {
		if got := hiddenCharacters("a" + string(r) + "b\n"); len(got) != 1 {
			t.Errorf("U+%04X is not found as hidden: %v", r, got)
		}
	}
	for _, shown := range "a -_.#`|*~\t" + string([]rune{0x2014, 0x2192}) {
		if got := hiddenCharacters("a" + string(shown) + "b\n"); len(got) != 0 {
			t.Errorf("U+%04X is held as hidden: %v", shown, got)
		}
	}

	root := repoRoot(t)
	for _, page := range pages(t, root) {
		for _, found := range hiddenCharacters(readFile(t, root, page)) {
			t.Errorf("%s %s", page, found)
		}
	}
}

// hiddenCharacters says, one entry each, where a character no reader can see
// stands: controls and format characters, the line and paragraph separators,
// every space but the ASCII one, the variation selectors, the Hangul fillers
// and the Braille blank.
func hiddenCharacters(body string) []string {
	var found []string
	for i, line := range strings.Split(body, "\n") {
		for _, r := range line {
			hidden := r != '\t' && (unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) ||
				(unicode.Is(unicode.Zs, r) && r != ' ') ||
				(r >= 0xfe00 && r <= 0xfe0f) || (r >= 0xe0100 && r <= 0xe01ef) ||
				r == 0x115f || r == 0x1160 || r == 0x3164 || r == 0xffa0 || r == 0x2800)
			if hidden {
				found = append(found, fmt.Sprintf("line %d holds U+%04X, which no reader can see", i+1, r))
			}
		}
	}
	return found
}

func TestTheStartPageIsTitledAsTheReadme(t *testing.T) {
	root := repoRoot(t)
	for _, page := range []string{"README.md", "docs/01-readme.md"} {
		title, _, _ := strings.Cut(readFile(t, root, page), "\n")
		if title != startTitle {
			t.Errorf("%s opens with %q, want %q", page, title, startTitle)
		}
	}
}

// A name the docs give a setting is one a reader types into a chart's values or a unit file, so
// the docs are held to what the configuration reads: a variable that was renamed or never was
// stays in a page until someone finds it by trying it. The names the platform refuses are named
// on purpose, to say what to use in their place, so they are known too.
func TestEveryVariableTheDocsNameIsOneTheConfigReads(t *testing.T) {
	known := slices.Concat(config.Variables(), config.Refused())

	if got := unknownVariables("a `QUORUM_PLATFORM_LISTEN`, QUORUM_PLATFORM_LISTENING and `QUORUM_PLATFORM_*`\n", known); !slices.Equal(got, []string{"QUORUM_PLATFORM_LISTENING"}) {
		t.Errorf("unknownVariables found %v, want QUORUM_PLATFORM_LISTENING alone: a name that only begins like a variable is none", got)
	}
	if got := unknownVariables("QUORUM_PLATFORM_OIDC_CLIENT_SECRET is refused, and QUORUM_PLATFORM_SESSION_KEY_FILE is read\n", known); len(got) != 0 {
		t.Errorf("unknownVariables found %v, want none: a refused variable is named to be refused", got)
	}

	root := repoRoot(t)
	named := 0
	for _, page := range pages(t, root) {
		body := readFile(t, root, page)
		named += len(variableName.FindAllString(body, -1))
		for _, name := range unknownVariables(body, known) {
			t.Errorf("%s names %s, which the configuration does not read: is it renamed?", page, name)
		}
	}
	if named == 0 {
		t.Fatal("found no QUORUM_PLATFORM_ variable in the docs, which cannot be right")
	}
}

var variableName = regexp.MustCompile(`QUORUM_PLATFORM_[A-Z0-9_]*[A-Z0-9]`)

// unknownVariables are the variables a text names that known does not hold, in the order they stand.
func unknownVariables(body string, known []string) []string {
	var unknown []string
	for _, name := range variableName.FindAllString(body, -1) {
		if !slices.Contains(known, name) && !slices.Contains(unknown, name) {
			unknown = append(unknown, name)
		}
	}
	return unknown
}

// The other way: a setting nobody wrote down is one no operator finds. The configuration page
// lists each variable the configuration reads, in the order the configuration lists them.
func TestEveryVariableTheConfigReadsIsDocumented(t *testing.T) {
	const page = "docs/20-using/40-configuration.md"

	table := "## Every setting\n\n| Variable | Default | Holds |\n| --- | --- | --- |\n" +
		"| `QUORUM_PLATFORM_A`, `QUORUM_PLATFORM_B` | x | y |\n| `QUORUM_PLATFORM_C` | x | y |\n| `OTEL_*` | x | y |\n\n## Next\n"
	if got := documentedVariables(table); !slices.Equal(got, []string{"QUORUM_PLATFORM_A", "QUORUM_PLATFORM_B", "QUORUM_PLATFORM_C"}) {
		t.Errorf("documentedVariables read %v from the table, want its three variables in order", got)
	}

	documented := documentedVariables(readFile(t, repoRoot(t), page))
	for _, name := range config.Variables() {
		if !slices.Contains(documented, name) {
			t.Errorf("%s has no row in %s's table of every setting", name, page)
		}
	}
	if !slices.Equal(documented, config.Variables()) {
		t.Errorf("%s lists the variables as\n%v\nwant the configuration's order\n%v", page, documented, config.Variables())
	}
}

// documentedVariables are the variables in the first column of a page's table of every setting.
func documentedVariables(body string) []string {
	_, after, found := strings.Cut("\n"+body, "\n## Every setting\n")
	if !found {
		return nil
	}
	if before, _, found := strings.Cut(after, "\n## "); found {
		after = before
	}
	var names []string
	for _, line := range strings.Split(after, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		cell, _, _ := strings.Cut(strings.TrimPrefix(line, "|"), "|")
		names = append(names, variableName.FindAllString(cell, -1)...)
	}
	return names
}

// The migrations are numbered by their files, and three sentences of the docs quote that number:
// what migrate prints the first time, what it prints on every start after, and the schema the
// readiness check compares. Each is true of today's files and false at the next, with nothing in
// the page to say so, so a test counts the files and holds the pages to the count.
func TestTheMigrationNumberTheDocsQuoteIsTheNumberOfMigrations(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		count      int
		want       []string
	}{
		{"the first run and the later one", "migrated the database from 0 to 7; organization default\nthe database is already at 7; organization default\n", 7, nil},
		{"a first run that is one migration short", "migrated the database from 0 to 6; organization default\n", 7, []string{"migrated the database from 0 to 6"}},
		{"a later run that is one migration ahead", "the database is already at 8; organization default\n", 7, []string{"the database is already at 8"}},
		{"the schema the binary holds", "the database's schema 0006 is older than this binary's 0007: run it\n", 7, nil},
		{"the schema the binary holds, when it is not this one", "schema 0008 is newer than this binary's 0009\n", 7, []string{"this binary's 0009"}},
		{"the count in words", "built by seven migrations embedded in the binary\n", 7, nil},
		{"the count in words, when it is not this one", "built by six migrations embedded in the binary\n", 7, []string{"built by six migrations"}},
		{"a count of two words", "built by twenty-one migrations embedded in the binary\n", 21, nil},
		{"a count of two words, when it is not this one", "built by twenty-one migrations embedded in the binary\n", 7, []string{"built by twenty-one migrations"}},
	} {
		if got := wrongMigrationNumbers(tc.body, tc.count); !slices.Equal(got, tc.want) {
			t.Errorf("%s: wrongMigrationNumbers = %v, want %v", tc.name, got, tc.want)
		}
	}

	root := repoRoot(t)
	entries, err := os.ReadDir(filepath.Join(root, "internal", "store", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if migrationFile.MatchString(entry.Name()) {
			count++
		}
	}
	if count == 0 {
		t.Fatal("found no migration under internal/store/migrations, which cannot be right")
	}
	for _, page := range pages(t, root) {
		for _, wrong := range wrongMigrationNumbers(readFile(t, root, page), count) {
			t.Errorf("%s says %q, and the platform holds %d migrations", page, wrong, count)
		}
	}
}

var (
	migrationFile     = regexp.MustCompile(`^\d+_.+\.sql$`)
	migrationSentence = regexp.MustCompile(`migrated the database from 0 to (\d+)|the database is already at (\d+)|this binary's (\d{4})|built by ([\w-]+) migrations`)
	numberWords       = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen", "twenty", "twenty-one", "twenty-two"}
)

// wrongMigrationNumbers are the sentences of a text that name another number of migrations than
// count, as the words are written: the number migrate prints, the schema of the binary, the count.
func wrongMigrationNumbers(body string, count int) []string {
	var wrong []string
	for _, m := range migrationSentence.FindAllStringSubmatch(body, -1) {
		said := ""
		switch {
		case m[1] != "":
			said = m[1]
		case m[2] != "":
			said = m[2]
		case m[3] != "":
			said = strings.TrimLeft(m[3], "0")
		default:
			said = fmt.Sprint(slices.Index(numberWords, m[4]))
		}
		if said != fmt.Sprint(count) {
			wrong = append(wrong, m[0])
		}
	}
	return wrong
}

// The threat model names, for each threat the platform tests, the tests that hold its control, so
// that the page cannot say a control is tested when its test was renamed or never written. A
// name is a Go test function or the title of a spec, found in the tree; and the threats this
// version tests each cite at least one.
func TestTheThreatModelNamesATestThatExistsForEachRow(t *testing.T) {
	index := testIndex{goTests: map[string]bool{"TestOne": true}, titles: map[string]bool{"does the thing": true, "keeps the owner's word": true}}
	required := []string{"T1", "T2"}
	for _, tc := range []struct {
		name string
		rows []string
		want []string
	}{
		{"every threat cites tests that exist", []string{"| T1 | a | b | `TestOne`, `does the thing` |", "| T2 | a | b | `keeps the owner's word` |"}, nil},
		{"a Go test that is not there", []string{"| T1 | a | b | `TestTwo` |", "| T2 | a | b | `TestOne` |"}, []string{"T1 cites `TestTwo`, which is no Go test and no spec's title in the tree"}},
		{"a title that is not there", []string{"| T1 | a | b | `TestOne`, `does another thing` |", "| T2 | a | b | `TestOne` |"}, []string{"T1 cites `does another thing`, which is no Go test and no spec's title in the tree"}},
		{"a threat that cites no test", []string{"| T1 | a | b | `TestOne` |", "| T2 | a | b | none |"}, []string{"T2 cites no test"}},
		{"a threat with no row", []string{"| T1 | a | b | `TestOne` |"}, []string{"T2 cites no test"}},
		{"a threat that is held to say it is not held, and needs no test", []string{"| T1 | a | b | `TestOne` |", "| T2 | a | b | `TestOne` |", "| T3 | a | b | none |"}, nil},
	} {
		page := "| Threat | What | Control | Tests |\n| --- | --- | --- | --- |\n" + strings.Join(tc.rows, "\n") + "\n"
		if got := threatModelProblems(page, index, required); !slices.Equal(got, tc.want) {
			t.Errorf("%s: threatModelProblems = %q, want %q", tc.name, got, tc.want)
		}
	}

	root := repoRoot(t)
	page := readFile(t, root, "docs/30-security/20-threat-model.md")
	for _, problem := range threatModelProblems(page, indexTests(t, root), []string{"T1", "T2", "T4", "T5", "T6", "T10", "T15", "T16", "T19", "T24", "T26", "T28", "T29", "T30"}) {
		t.Error(problem)
	}
}

// testIndex is what the tree holds a test as: the names of its Go test functions, and the titles
// its specs give their tests.
type testIndex struct{ goTests, titles map[string]bool }

func (i testIndex) has(name string) bool { return i.goTests[name] || i.titles[name] }

var (
	goTest    = regexp.MustCompile(`(?m)^func (Test\w+)\(`)
	specTitle = regexp.MustCompile(`\b(?:test|it|describe)(?:\.[A-Za-z]+)*\(\s*(?:'((?:\\.|[^'\\])*)'|"((?:\\.|[^"\\])*)")`)
	threatRow = regexp.MustCompile(`^\|\s*(T\d+)\s*\|`)
	citation  = regexp.MustCompile("`([^`]+)`")
)

// indexTests reads the tests of the tree: the Go ones of every package, and the specs of the web
// app's unit tests and browser suite.
func indexTests(t *testing.T, root string) testIndex {
	t.Helper()
	index := testIndex{goTests: map[string]bool{}, titles: map[string]bool{}}
	skip := map[string]bool{"node_modules": true, ".git": true, ".local": true, ".superpowers": true, ".tools": true, "bin": true, "dist": true}
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skip[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case strings.HasSuffix(file, "_test.go"):
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			for _, m := range goTest.FindAllStringSubmatch(string(raw), -1) {
				index.goTests[m[1]] = true
			}
		case strings.HasSuffix(file, ".spec.ts"):
			raw, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			for _, m := range specTitle.FindAllStringSubmatch(string(raw), -1) {
				title := m[1] + m[2]
				index.titles[strings.NewReplacer(`\'`, `'`, `\"`, `"`).Replace(title)] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(index.goTests) == 0 || len(index.titles) == 0 {
		t.Fatalf("found %d Go tests and %d spec titles in the tree, which cannot be right", len(index.goTests), len(index.titles))
	}
	return index
}

// threatModelProblems are what is wrong with a threat model's table of threats: a test a row cites
// that the tree does not hold, a row that cites none, and a threat that must be tested and has no
// row. A row begins with the threat's name and cites its tests in backticks in its last column.
func threatModelProblems(page string, index testIndex, required []string) []string {
	var problems []string
	rows := map[string]bool{}
	for _, line := range strings.Split(page, "\n") {
		m := threatRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		cells := strings.Split(strings.TrimSuffix(strings.TrimSpace(line), "|"), "|")
		cited := citation.FindAllStringSubmatch(cells[len(cells)-1], -1)
		rows[m[1]] = true
		if len(cited) == 0 && slices.Contains(required, m[1]) {
			problems = append(problems, m[1]+" cites no test")
		}
		for _, name := range cited {
			if !index.has(name[1]) {
				problems = append(problems, fmt.Sprintf("%s cites `%s`, which is no Go test and no spec's title in the tree", m[1], name[1]))
			}
		}
	}
	for _, threat := range required {
		if !rows[threat] {
			problems = append(problems, threat+" cites no test")
		}
	}
	return problems
}

// No file the repository tracks hides a character: the docs are read for it above, and a source
// file is read for it by a person who sees what a renderer draws and not what a compiler reads.
// A bidi override makes a comment visibly end before code that is still in it, and a zero-width
// character makes two names that look the same different, and neither is seen in a review. Every
// tracked file is read whatever it is called; a file is passed over only by its exact path or its
// extension, each with its reason, and none is needed while every tracked file is text.
func TestNoTrackedFileHidesACharacter(t *testing.T) {
	dir := t.TempDir()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("no git on the PATH: the test lists the tracked files with it, and a test that finds none of what it needs fails: %v", err)
	}
	rlo, zwsp := string(rune(0x202e)), string(rune(0x200b))
	write := func(rel, content string) {
		t.Helper()
		file := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		t.Helper()
		if out, err := gitIn(dir, args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	write("main.go", "package main\n\n// ends "+rlo+" here\n")
	write("charts/x/templates/_helpers.tpl", "{{/* "+zwsp+" */}}\n")
	write("mise.toml", "[tools]\ngo = \"1."+rlo+"\"\n")
	write("README", "plain\n")
	write("bad.bin", "a\x00b\x80")
	write("kept.bin", "a"+rlo+"\x00")
	write("other.dat", "a"+rlo+"\n")
	write("vendored/release.json", "{\"a\": \""+zwsp+"\"}\n")
	run("add", "--", "main.go", "charts/x/templates/_helpers.tpl", "mise.toml", "README", "bad.bin", "kept.bin", "other.dat", "vendored/release.json")
	write("untracked.md", "an override "+rlo+" nobody added\n")

	found, err := hiddenInTrackedFiles(dir, map[string]string{"kept.bin": "a test's own binary", ".dat": "every file of this extension is data", "vendored/release.json": "a vendored file, whose bytes are what they are"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"bad.bin", "charts/x/templates/_helpers.tpl", "main.go", "mise.toml"}
	if len(found) != len(want) {
		t.Fatalf("found %q, want a finding in each of %q and in no other file: an untracked file, and a file passed over by its path, are not read", found, want)
	}
	for i, file := range want {
		if !strings.HasPrefix(found[i], file+":") {
			t.Errorf("found %q, want a finding in %s", found[i], file)
		}
	}
	if !strings.HasPrefix(found[3], "mise.toml:2 holds U+202E") {
		t.Errorf("found %q, want the line and the character of the override in mise.toml", found[3])
	}

	real, err := hiddenInTrackedFiles(repoRoot(t), trackedFilesLeftUnread)
	if err != nil {
		t.Fatalf("git did not list the repository's tracked files: %v", err)
	}
	for _, finding := range real {
		t.Error(finding)
	}
}

// trackedFilesLeftUnread are the files git tracks that this test does not read, each by its exact
// path or by its extension (".png"), with the reason beside it. A file that holds a character
// nobody sees is fixed when it is ours and never listed here to pass.
var trackedFilesLeftUnread = map[string]string{".png": "the docs' screenshots, which are images and no text"}

// hiddenInTrackedFiles says, one entry each and sorted by file, where a file git tracks under root
// holds a character no reader can see, or is no UTF-8 at all.
func hiddenInTrackedFiles(root string, unread map[string]string) ([]string, error) {
	listed, err := gitIn(root, "ls-files", "-z").Output()
	if err != nil {
		return nil, err
	}
	var found []string
	for _, rel := range strings.Split(string(listed), "\x00") {
		if rel == "" {
			continue
		}
		if _, byPath := unread[rel]; byPath {
			continue
		}
		if _, byExtension := unread[path.Ext(rel)]; byExtension && path.Ext(rel) != "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			// Deleted in the working tree and not yet committed: nothing there to read.
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if !utf8.Valid(data) {
			found = append(found, rel+": is no valid UTF-8")
			continue
		}
		for _, hidden := range hiddenCharacters(string(data)) {
			found = append(found, rel+":"+strings.Replace(hidden, "line ", "", 1))
		}
	}
	slices.Sort(found)
	return found, nil
}

// gitIn is git run in dir, whatever repository the environment names: a hook that runs the tests
// may export GIT_DIR, and that would list its files rather than dir's. It trusts dir whoever owns
// it: a checkout mounted into a container that runs as root is another user's, which git refuses
// as of dubious ownership unless told otherwise.
func gitIn(dir string, args ...string) *exec.Cmd {
	cmd := exec.Command("git", append([]string{"-c", "safe.directory=*", "-C", dir}, args...)...)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	return cmd
}

// A page says what the platform does, and a promise of a later version rots the day the plan
// changes: nothing holds it, and a reader plans around it. Each phrase below is how such a
// promise is worded, and a page that holds one says what the platform does now instead. A number
// of a release is no promise: the docs quote quorum's releases, which stand above the platform's own.
var laterVersionPromises = regexp.MustCompile(
	`(?i)\b(a later version|a future version|a later release|a future release|will come|is coming|coming soon|planned for)\b`)

func TestNoPagePromisesALaterVersion(t *testing.T) {
	for _, tc := range []struct {
		line  string
		found bool
	}{
		{"Another setting arrives with a later version.", true},
		{"A Future Release writes it.", true},
		{"More will come.", true},
		{"Search is coming soon.", true},
		{"Exports are planned for 0.4.0.", true},
		{"The release a later one may follow.", false},
		{"quorum 0.18.0 and later are read.", false},
		{"A page that comes with a setting.", false},
	} {
		if got := laterVersionPromises.MatchString(tc.line); got != tc.found {
			t.Errorf("%q: found = %v, want %v", tc.line, got, tc.found)
		}
	}

	root := repoRoot(t)
	for _, page := range pages(t, root) {
		for i, line := range strings.Split(readFile(t, root, page), "\n") {
			if found := laterVersionPromises.FindString(line); found != "" {
				t.Errorf("%s:%d promises a later version (%q); say what the platform does now", page, i+1, found)
			}
		}
	}
}

// The README leads with two screenshots, and an image committed is in the history for good: each is
// held to what the screenshots' spec writes (a dashboard at 1,280 by 1,210, tall enough for the map by
// file to show whole) and to the size a rewrite may cost, so that a larger or differently shaped one
// fails before it is committed.
func TestTheDocsImagesAreTheShotsTheSpecWritesAndUnder250KB(t *testing.T) {
	root := repoRoot(t)
	for _, name := range []string{"dashboard-light.png", "dashboard-dark.png"} {
		rel := "docs/images/" + name
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("%s: %v", rel, err)
			continue
		}
		if len(data) > 250*1024 {
			t.Errorf("%s is %d bytes, over 250 KB: compress it losslessly", rel, len(data))
		}
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Errorf("%s is no PNG: %v", rel, err)
			continue
		}
		if config.Width != 1280 || config.Height != 1210 {
			t.Errorf("%s is %d by %d, want 1280 by 1210", rel, config.Width, config.Height)
		}
	}
}
