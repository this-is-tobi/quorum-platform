package findings

import (
	"strings"
	"testing"
)

// maxCursor is the schema's bound on a cursor, in characters.
const maxCursor = 4096

// A cursor encodes the file sort's path twice, so the schema's bound holds a path of about 2,200 bytes: the figures
// the API reference gives for the file sort's next page, with a line and a finding number of five digits.
func TestTheFileSortsCursorHoldsAPathOfAboutTwoThousandTwoHundredBytes(t *testing.T) {
	slug := strings.Repeat("s", 64)
	for _, tc := range []struct {
		name   string
		across bool
		fits   int
	}{
		{"a project's queue", false, 2288},
		{"the queue across projects, for the longest slug", true, 2223},
	} {
		at := func(path int) int {
			c := cursor{sort: SortFile, k3: strings.Repeat("p", path), k4: 12345, number: 12345, slug: slug}
			return len(c.String(tc.across))
		}
		if got := at(tc.fits); got > maxCursor {
			t.Errorf("%s: a path of %d bytes makes a cursor of %d characters, want at most %d", tc.name, tc.fits, got, maxCursor)
		}
		if got := at(tc.fits + 1); got <= maxCursor {
			t.Errorf("%s: a path of %d bytes makes a cursor of %d characters, want more than %d", tc.name, tc.fits+1, got, maxCursor)
		}
	}
}
