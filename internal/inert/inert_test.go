package inert_test

import (
	"cmp"
	"encoding/json"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/inert"
)

// hidden is the class quorum's vectors name, built the way Go can: Go has no derived Default_Ignorable_Code_Point
// table, and its two parts that Cf does not cover, Other_Default_Ignorable_Code_Point and Variation_Selector, make
// the union equal the class the vectors state.
var hidden = []*unicode.RangeTable{
	unicode.Cc, unicode.Cf, unicode.Cs, unicode.Zl, unicode.Zp,
	unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector,
}

type vector struct {
	Name       string `json:"name"`
	Input      string `json:"input"`
	WellFormed bool   `json:"wellFormed"`
	InertLine  string `json:"inertLine"`
	InertPlain string `json:"inertPlain"`
	// Max is the limit of a vector that has one of its own, in place of the file's.
	Max int `json:"max"`
}

// The vectors of a release, each through both functions: a text as a line of a log, and as plain text a viewer may link.
func TestTheTextMatchesEveryHeldReleasesVectors(t *testing.T) {
	held, err := contracts.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(held.Versions()) == 0 {
		t.Fatal("the platform holds no release, so no vector is read")
	}
	for _, version := range held.Versions() {
		raw, ok := held.Vectors(version)
		if !ok {
			t.Fatalf("the platform holds quorum %s and has no vectors of it", version)
		}
		var file struct {
			Vectors  []vector `json:"vectors"`
			PlainMax int      `json:"plainMax"`
		}
		if err := json.Unmarshal(raw, &file); err != nil {
			t.Fatalf("the vectors of quorum %s: %v", version, err)
		}
		checked := 0
		for _, v := range file.Vectors {
			if !v.WellFormed {
				// A Go string decoded from JSON never holds a lone surrogate: encoding/json reads one as U+FFFD,
				// which is no hidden character, so these vectors have no Go form. The invalid UTF-8 a Go string
				// can hold is the next test's.
				continue
			}
			checked++
			t.Run(version+"/"+v.Name, func(t *testing.T) {
				if got := inert.Line(v.Input); got != v.InertLine {
					t.Errorf("Line(%q) = %q, want %q", v.Input, got, v.InertLine)
				}
				limit := cmp.Or(v.Max, file.PlainMax)
				if got := inert.Plain(v.Input, limit); got != v.InertPlain {
					t.Errorf("Plain(%q, %d) = %q, want %q", v.Input, limit, got, v.InertPlain)
				}
			})
		}
		if checked < 30 {
			t.Errorf("quorum %s: %d vectors checked of %d, which cannot be right", version, checked, len(file.Vectors))
		}
	}
}

func TestPlainBreaksWhatAViewerLinksAndNothingElse(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		limit    int
		want     string
	}{
		{"a mention", "ask @octocat", 100, "ask <U+0040>octocat"},
		{"a mention at the start", "@octocat", 100, "<U+0040>octocat"},
		{"a mention after a letter that is not ASCII", "é@octocat", 100, "é<U+0040>octocat"},
		{"two mentions side by side", "@@octocat", 100, "<U+0040><U+0040>octocat"},
		{"an address, which is no mention", "ada@example.com", 100, "ada@example.com"},
		{"an underscore before", "a_@example", 100, "a_@example"},
		{"a reference", "fixes #12", 100, "fixes <U+0023>12"},
		{"a heading, which is no reference", "# title #a", 100, "# title #a"},
		{"a link", "see https://example.com", 100, "see https<U+003A>//example.com"},
		{"a hidden character", "a" + string(rune(0x202E)) + "b", 100, "a<U+202E>b"},
		{"a text as long as the limit", "abc", 3, "abc"},
		{"a text over the limit", "abcd", 3, "abc…"},
		{"a limit that counts code points, and what was given", string(rune(0x1F600)) + string(rune(0x202E)) + "ab", 2, string(rune(0x1F600)) + "<U+202E>…"},
		{"no room at all", "a", 0, "…"},
		{"nothing", "", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := inert.Plain(tc.in, tc.limit); got != tc.want {
				t.Errorf("Plain(%q, %d) = %q, want %q", tc.in, tc.limit, got, tc.want)
			}
		})
	}
}

func TestLineShowsInvalidUTF8AsTheReplacementCharacter(t *testing.T) {
	broken := "a" + string([]byte{0xff, 0xc3}) + "b"
	if utf8.ValidString(broken) {
		t.Fatal("the fixture is valid UTF-8")
	}

	got := inert.Line(broken)

	want := "a" + string(rune(0xFFFD)) + string(rune(0xFFFD)) + "b"
	if got != want {
		t.Errorf("Line(%q) = %q, want %q", broken, got, want)
	}
	if !utf8.ValidString(got) {
		t.Errorf("Line(%q) = %q, which is not valid UTF-8", broken, got)
	}
}

func TestLineBreaksEachFormOfAWorkflowCommand(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"a command at the start", "::error::x", "<U+003A>:error::x"},
		{"a command after spaces", "   ::error::x", "   <U+003A>:error::x"},
		{"a command after a tab, which is shown first", "\t::error::x", "<U+0009>::error::x"},
		{"a command after a line break, which is shown first", "a\n::error::x", "a<U+000A>::error::x"},
		{"a colon alone", ":error", ":error"},
		{"a command that is not at the start", "run ::error::x", "run ::error::x"},
		{"a legacy command", "##[add-mask]e", "##<U+005B>add-mask]e"},
		{"each legacy command", "##[a] ##[b]", "##<U+005B>a] ##<U+005B>b]"},
		{"both forms", "::x ##[y]", "<U+003A>:x ##<U+005B>y]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := inert.Line(tc.in); got != tc.want {
				t.Errorf("Line(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestLineHoldsNoHiddenCharacterWhateverItIsGiven(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		got := inert.Line("a" + string(r) + "b")
		for _, shown := range got {
			if unicode.In(shown, hidden...) {
				t.Fatalf("Line of U+%04X holds the hidden character U+%04X: %q", r, shown, got)
			}
		}
		if unicode.In(r, hidden...) && !strings.Contains(got, "<U+") {
			t.Fatalf("Line of the hidden U+%04X shows no label: %q", r, got)
		}
		if !unicode.In(r, hidden...) && got != "a"+string(r)+"b" {
			t.Fatalf("Line of the visible U+%04X is %q, want it as it is", r, got)
		}
	}
}

func TestLineIsIdempotent(t *testing.T) {
	for _, in := range []string{
		"::error::x", "##[group]", "a" + string(rune(0x202E)) + "b", "\x1b[31m", "  ::x ##[y]", "plain", "",
	} {
		once := inert.Line(in)
		if twice := inert.Line(once); twice != once {
			t.Errorf("Line(Line(%q)) = %q, want %q", in, twice, once)
		}
	}
}

// A claim that goes back to a panel is the one it read: a hidden character is shown, and nothing else of it is changed.
func TestVisibleChangesTheHiddenCharactersAlone(t *testing.T) {
	bidi, face := string(rune(0x202E)), string(rune(0x1F600))
	for _, tc := range []struct {
		name, in string
		limit    int
		want     string
	}{
		{"plain text", "The caller checks it.", 500, "The caller checks it."},
		{"what a viewer would link", "ask @octocat, see #12 and https://example.com ::error::x ##[y]", 500, "ask @octocat, see #12 and https://example.com ::error::x ##[y]"},
		{"hidden characters", "a" + bidi + "b\nc\x1b[31m", 500, "a<U+202E>b<U+000A>c<U+001B>[31m"},
		{"as many characters as fit", "abcdef", 4, "abcd"},
		{"no label is cut", "abc" + bidi + "d", 10, "abc"},
		{"a label that fits", "ab" + bidi + "d", 10, "ab<U+202E>"},
		{"UTF-16 units and no half of a pair", face + face, 3, face},
		{"nothing", "", 500, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := inert.Visible(tc.in, tc.limit); got != tc.want {
				t.Errorf("Visible(%q, %d) = %q, want %q", tc.in, tc.limit, got, tc.want)
			}
		})
	}
}
