package audit_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
)

// The examples are RFC 8785's own (section 3.2.2, 3.2.3 and 3.2.4), but for its numbers with a fraction, which an entry never
// holds. A character that cannot be seen, or that is written right to left, is made from its code point.

func TestCanonicalMatchesTheRFCsExamples(t *testing.T) {
	// Section 3.2.3: the keys sort by their UTF-16 code units, so the emoji, whose first unit is a surrogate, goes before a
	// letter of a higher code unit and a lower code point.
	sorted := map[string]any{
		string(rune(0x20AC)):  "Euro Sign",
		"\r":                  "Carriage Return",
		string(rune(0xFB33)):  "Hebrew Letter Dalet With Dagesh",
		"1":                   "One",
		string(rune(0x1F600)): "Emoji: Grinning Face",
		string(rune(0x80)):    "Control",
		string(rune(0xF6)):    "Latin Small Letter O With Diaeresis",
	}
	got, err := audit.Canonical(sorted)
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, value := range []string{
		"Carriage Return", "One", "Control", "Latin Small Letter O With Diaeresis", "Euro Sign", "Emoji: Grinning Face",
		"Hebrew Letter Dalet With Dagesh",
	} {
		at := strings.Index(string(got), `"`+value+`"`)
		if at <= last {
			t.Errorf("%q is at %d, after the one before it at %d: %s", value, at, last, got)
		}
		last = at
	}

	// Section 3.2.2's `string` and `literals`, whose bytes section 3.2.4 gives.
	got, err = audit.Canonical(map[string]any{
		"string":   string(rune(0x20AC)) + "$" + string(rune(0x0F)) + "\nA'B\"\\\\\"/",
		"literals": []any{nil, true, false},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := unhex(t, `7b 22 6c 69 74 65 72 61 6c 73 22 3a 5b 6e 75 6c 6c 2c 74 72 75 65 2c 66 61 6c 73 65 5d 2c
		22 73 74 72 69 6e 67 22 3a 22 e2 82 ac 24 5c 75 30 30 30 66 5c 6e 41 27 42 5c 22 5c 5c 5c 5c 5c 22 2f 22 7d`)
	if string(got) != string(want) {
		t.Errorf("the example is written\n%q\nwant\n%q", got, want)
	}
}

func TestCanonicalWritesEachKindOfValue(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   any
		want string
	}{
		{"null", nil, "null"},
		{"a whole number", 42, "42"},
		{"a negative one, of 64 bits", int64(-7), "-7"},
		{"one read from JSON", json.Number("9007199254740992"), "9007199254740992"},
		{"an empty object and an empty list", map[string]any{"b": []any{}, "a": map[string]any{}}, `{"a":{},"b":[]}`},
		{"the five short escapes", "\b\t\n\f\r", `"\b\t\n\f\r"`},
		{"what JSON leaves alone, and HTML does not", "</script>&" + string(rune(0x2028)) + string(rune(0x7F)), `"</script>&` + string(rune(0x2028)) + string(rune(0x7F)) + `"`},
		{"a character beyond the first plane", string(rune(0x1D11E)), `"` + string(rune(0x1D11E)) + `"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := audit.Canonical(tc.in)
			if err != nil || string(got) != tc.want {
				t.Errorf("got %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}

func TestCanonicalRefusesWhatItDoesNotWrite(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   any
	}{
		{"a number with a fraction", 1.5},
		{"a whole number held as one", 2.0},
		{"a fraction read from JSON", json.Number("1.5")},
		{"an exponent read from JSON", json.Number("1e3")},
		{"a whole number past 2^53", int64(1)<<53 + 1},
		{"a negative one past it", -(int64(1)<<53 + 1)},
		{"the smallest there is", int64(math.MinInt64)},
		{"a string that is no UTF-8", "a\xffb"},
		{"a key that is no UTF-8", map[string]any{"\xff": 1}},
		{"a surrogate alone, as Go writes it", string([]byte{0xED, 0xA0, 0x80})},
		{"a struct", struct{ A string }{"a"}},
		{"a map of strings", map[string]string{"a": "b"}},
		{"one inside a list", []any{1, 1.5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := audit.Canonical(tc.in); err == nil {
				t.Errorf("wrote %q, want an error", got)
			}
		})
	}
}
