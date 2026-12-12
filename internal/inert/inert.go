// Package inert makes a text one line of a terminal or a CI log can print: the rules quorum's own inertLine
// follows, held to the vectors every release it writes carries (the platform holds them, and a test reads each).
// Nothing here is the platform's own: it imports the standard library alone, since the runner that prints a
// platform's words links it.
package inert

import (
	"fmt"
	"strings"
	"unicode"
)

// hidden is quorum's class of the characters a person cannot see: the control, format and surrogate characters,
// the default ignorable code points and the line and paragraph separators. Go has no derived
// Default_Ignorable_Code_Point table; Cf covers most of the property, and its other two parts are the tables below,
// so the union is the class the vectors state.
var hidden = []*unicode.RangeTable{
	unicode.Cc, unicode.Cf, unicode.Cs, unicode.Zl, unicode.Zp,
	unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector,
}

// Line is the text as one line of a terminal or a log shows it. Every hidden character is shown as <U+XXXX>, in
// upper case and four digits at least, so the line holds no line break of its own, starts no escape sequence, and
// no character of the class reorders or hides its text. A byte that is no UTF-8 is the replacement character,
// which is no hidden character. Then both forms of a GitHub Actions workflow command are broken: a line that starts
// with `::` once its leading white space is trimmed shows its first colon as <U+003A>, and each `##[` shows its
// bracket as <U+005B>.
//
// Apply it to the whole line: two inert pieces printed side by side can still meet as `::` or `##[`.
func Line(text string) string {
	var shown strings.Builder
	shown.Grow(len(text))
	for _, r := range text {
		if unicode.In(r, hidden...) {
			fmt.Fprintf(&shown, "<U+%04X>", r)
			continue
		}
		shown.WriteRune(r)
	}
	line := shown.String()

	// The white space that is left is the Unicode White_Space property, which is what a runner trims: a tab, a line
	// break and the next-line character are controls, and are labels by now.
	if rest := strings.TrimLeftFunc(line, unicode.IsSpace); strings.HasPrefix(rest, "::") {
		colon := len(line) - len(rest)
		line = line[:colon] + "<U+003A>" + line[colon+1:]
	}
	return strings.ReplaceAll(line, "##[", "##<U+005B>")
}
