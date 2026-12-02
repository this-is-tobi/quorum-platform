package ingest

import "strings"

// PostgreSQL's text and jsonb refuse U+0000, and a result may hold it: quorum stores a vote's
// reasoning as it came and an evidence "hidden characters included", and a gap's detail is a
// server's text. A valid result must never be a 500, so every text and every key the platform
// stores holds the eight characters <U+0000> in its place, which the web app draws exactly as it
// draws the character. The exact bytes stay in the run, gzipped, and are what a download serves.
const nulLabel = "<U+0000>"

var nulCharacter = string(rune(0))

// labelString is s with each U+0000 written as its label.
func labelString(s string) string {
	if !strings.Contains(s, nulCharacter) {
		return s
	}
	return strings.ReplaceAll(s, nulCharacter, nulLabel)
}

// labelNUL writes the label in place of U+0000 in every string and every key of a decoded JSON
// value, in place: what it returns is the value it was given, or its label for a string.
func labelNUL(v any) any {
	switch x := v.(type) {
	case string:
		return labelString(x)
	case []any:
		for i := range x {
			x[i] = labelNUL(x[i])
		}
	case map[string]any:
		for key, item := range x {
			item = labelNUL(item)
			if clean := labelString(key); clean != key {
				delete(x, key)
				x[clean] = item
			} else {
				x[key] = item
			}
		}
	}
	return v
}
