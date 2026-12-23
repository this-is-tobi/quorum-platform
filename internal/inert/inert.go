// Package inert makes a text one line of a terminal or a CI log can print, or plain text a viewer finds nothing to link in: the
// rules quorum's own inertLine and inertPlain follow, held to the vectors every release it writes carries (the platform holds
// them, and a test reads each).
// Nothing here is the platform's own: it imports the standard library alone, since the runner that prints a
// platform's words links it.
package inert

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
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
	line := visible(text)

	// The white space that is left is the Unicode White_Space property, which is what a runner trims: a tab, a line
	// break and the next-line character are controls, and are labels by now.
	if rest := strings.TrimLeftFunc(line, unicode.IsSpace); strings.HasPrefix(rest, "::") {
		colon := len(line) - len(rest)
		line = line[:colon] + "<U+003A>" + line[colon+1:]
	}
	return strings.ReplaceAll(line, "##[", "##<U+005B>")
}

// Plain is the text for a place that is no log and that a viewer may still link, such as a message of a SARIF file: its first
// limit characters, every hidden one shown as Line shows it, and what a viewer makes a link of broken. An @ that no ASCII letter,
// digit or underscore precedes would name a person, a # before a digit an issue, and :// an address: each is written as the label
// of its character. An ellipsis follows when the text held more. The limit is on what was given, so no label is cut.
func Plain(text string, limit int) string {
	head, more := first(text, limit)
	shown := visible(head)

	var plain strings.Builder
	plain.Grow(len(shown))
	for i := 0; i < len(shown); i++ {
		switch at := shown[i]; {
		case at == '@' && (i == 0 || !isWord(shown[i-1])):
			plain.WriteString("<U+0040>")
		case at == '#' && i+1 < len(shown) && isDigit(shown[i+1]):
			plain.WriteString("<U+0023>")
		case at == ':' && strings.HasPrefix(shown[i:], "://"):
			plain.WriteString("<U+003A>")
		default:
			plain.WriteByte(at)
		}
	}
	if more {
		plain.WriteRune(ellipsis)
	}
	return plain.String()
}

// Visible is the text with every hidden character shown as Line shows it and nothing else of it changed, for a reader that must have
// what was written: as many of its characters as fit in limit UTF-16 units, which quorum counts a text in. No label is cut.
func Visible(text string, limit int) string {
	var shown strings.Builder
	units := 0
	for _, r := range text {
		one := visible(string(r))
		for _, c := range one {
			units += utf16.RuneLen(c)
		}
		if units > limit {
			break
		}
		shown.WriteString(one)
	}
	return shown.String()
}

// ellipsis is what follows a text that was cut.
const ellipsis = '…'

// first is the first limit characters of the text, and whether it holds more.
func first(text string, limit int) (head string, more bool) {
	count := 0
	for at := range text {
		if count >= limit {
			return text[:at], true
		}
		count++
	}
	return text, false
}

// visible is the text with each hidden character shown as <U+XXXX>, and nothing else changed.
func visible(text string) string {
	var shown strings.Builder
	shown.Grow(len(text))
	for _, r := range text {
		if unicode.In(r, hidden...) {
			fmt.Fprintf(&shown, "<U+%04X>", r)
			continue
		}
		shown.WriteRune(r)
	}
	return shown.String()
}

func isDigit(b byte) bool { return '0' <= b && b <= '9' }

// isWord says whether a byte is one a viewer reads as part of a word before a mention: ASCII alone, whatever the letter.
func isWord(b byte) bool {
	return isDigit(b) || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || b == '_'
}
