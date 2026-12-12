package inert_test

import (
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
}

func TestLineMatchesEveryHeldReleasesVectors(t *testing.T) {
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
			Vectors []vector `json:"vectors"`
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
			})
		}
		if checked < 30 {
			t.Errorf("quorum %s: %d vectors checked of %d, which cannot be right", version, checked, len(file.Vectors))
		}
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
