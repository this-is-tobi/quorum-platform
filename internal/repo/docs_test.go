package repo

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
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
