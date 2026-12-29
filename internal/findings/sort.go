package findings

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// Sort is the order a queue is read in, which the query's keys compute and the cursor names.
type Sort string

// The sorts of the queue. Each ends in the finding's number, so that no two findings tie.
const (
	// SortLevel is the queue's own order: the rank (high, medium, low, unreviewed, discarded), then the most recently seen.
	SortLevel Sort = "level"
	// SortFirstSeen puts the oldest finding first.
	SortFirstSeen Sort = "first-seen"
	// SortLastSeen puts the most recently seen finding first.
	SortLastSeen Sort = "last-seen"
	// SortFile is the path in byte order, then the line; across projects, one project's findings and then the next's.
	SortFile Sort = "file"
)

// ranks are the number of kinds of row the level sort orders by: the three levels, the unreviewed and the discarded.
const ranks = 5

// The times a cursor may name, which are the times a result is received at: from 1970, as microseconds, to the
// last second of the year 9999. A time past either is one the database may not keep, and no page gave it.
var (
	earliestSeen = time.UnixMicro(0).UTC()
	latestSeen   = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
)

// cursor is the place in the queue after which a page begins: the keys of the last row of the page before, as the
// queue's query computes them for the sort it was given. A key the sort does not use is 0, or empty. The queue across
// projects adds the project's slug, since two projects may each hold a finding of the same number and place, and
// by file one project's findings come before the next's; it is empty on a project's own queue, whose cursor does
// not name it.
type cursor struct {
	sort       Sort
	k1         int32
	k2         int64
	k3         string
	k4, number int32
	slug       string
}

// String is base64url("<sort>:<k1>:<k2>:<base64url(k3)>:<k4>:<k5>"): k3 is a path, which may hold a colon. Across
// projects the text ends in the slug too, as base64url, after one more colon.
func (c cursor) String(across bool) string {
	text := fmt.Sprintf("%s:%d:%d:%s:%d:%d", c.sort, c.k1, c.k2, base64.RawURLEncoding.EncodeToString([]byte(c.k3)), c.k4, c.number)
	if across {
		text += ":" + base64.RawURLEncoding.EncodeToString([]byte(c.slug))
	}
	return base64.RawURLEncoding.EncodeToString([]byte(text))
}

// cursorOf is the cursor that reads the page after a row.
func cursorOf(sort Sort, r db.QueueRowsRow) cursor {
	return cursor{sort: sort, k1: r.K1, k2: r.K2, k3: r.K3, k4: r.K4, number: r.Number, slug: r.ProjectSlug}
}

func notACursor() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: cursor: it is not one this platform gave.")
}

// parseCursor reads a cursor a page gave, and refuses anything else: one of another sort than the request's, one
// of another shape (across projects, one that names the project), and one whose keys no row of the sort has.
func parseCursor(text string, sort Sort, across bool) (*cursor, error) {
	if text == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(text)
	parts := strings.Split(string(raw), ":")
	if err != nil || len(parts) != 6+boolToInt(across) || parts[0] != string(sort) {
		return nil, notACursor()
	}
	k1, errRank := strconv.ParseInt(parts[1], 10, 32)
	k2, errTime := strconv.ParseInt(parts[2], 10, 64)
	path, errPath := base64.RawURLEncoding.DecodeString(parts[3])
	k4, errLine := strconv.ParseInt(parts[4], 10, 32)
	number, errNumber := strconv.ParseInt(parts[5], 10, 32)
	if errRank != nil || errTime != nil || errPath != nil || errLine != nil || errNumber != nil || number < 1 {
		return nil, notACursor()
	}
	c := cursor{sort: sort, k1: int32(k1), k2: k2, k3: string(path), k4: int32(k4), number: int32(number)}
	if across {
		slug, errSlug := base64.RawURLEncoding.DecodeString(parts[6])
		if errSlug != nil || len(slug) == 0 || len(slug) > maxSlugBytes || !utf8.Valid(slug) || strings.ContainsRune(string(slug), 0) {
			return nil, notACursor()
		}
		c.slug = string(slug)
	}
	if !c.keysBelong() {
		return nil, notACursor()
	}
	return &c, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// maxSlugBytes bounds the slug a cursor names, which no project's slug is longer than.
const maxSlugBytes = 256

// keysBelong says whether the keys are some a row of the cursor's sort has: the rank of a row, a time the database
// keeps (negated where the order is the latest first), a path that is text, a line, and for the keys a sort does
// not use, none.
func (c cursor) keysBelong() bool {
	oldest, latest := earliestSeen.UnixMicro(), latestSeen.UnixMicro()
	switch c.sort {
	case SortLevel:
		return c.k1 >= 0 && c.k1 < ranks && -c.k2 >= oldest && -c.k2 <= latest && c.k3 == "" && c.k4 == 0
	case SortLastSeen:
		return c.k1 == 0 && -c.k2 >= oldest && -c.k2 <= latest && c.k3 == "" && c.k4 == 0
	case SortFirstSeen:
		return c.k1 == 0 && c.k2 >= oldest && c.k2 <= latest && c.k3 == "" && c.k4 == 0
	case SortFile:
		return c.k1 == 0 && c.k2 == 0 && c.k4 >= 0 && utf8.ValidString(c.k3) && !strings.ContainsRune(c.k3, 0)
	}
	return false
}
