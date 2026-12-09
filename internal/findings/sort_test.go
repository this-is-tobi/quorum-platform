package findings_test

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// the sorts the queue knows, as the sort parameter spells them.
var sorts = []string{"level", "first-seen", "last-seen", "file"}

// queueSorted reads the queue as the filter line keeps it and the sort orders it, all of it on one page.
func (e *env) queueSorted(q, sort string) findings.Queue {
	e.T.Helper()
	rec, queue := e.queueAt(url.Values{"q": {q}, "sort": {sort}, "limit": {"200"}})
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the queue for %q by %s answered %d %q", q, sort, rec.Code, rec.Body)
	}
	return queue
}

// pageIn reads a finding's page as a viewer does, opened from the queue at a filter line and a sort.
func (e *env) pageIn(finding int, q, sort string) findings.FindingPage {
	e.T.Helper()
	target := "/v1/projects/alpha/findings/" + strconv.Itoa(finding) + "?" + url.Values{"q": {q}, "sort": {sort}}.Encode()
	rec := e.Do(http.MethodGet, target, e.viewer, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the page of finding %d at %q by %s answered %d %q", finding, q, sort, rec.Code, rec.Body)
	}
	return decoded[findings.FindingPage](e.T, rec)
}

func numbersOf(queue findings.Queue) []int {
	out := make([]int, len(queue.Rows))
	for i, r := range queue.Rows {
		out[i] = r.Number
	}
	return out
}

// seenAt gives a finding the times it was first and last seen, which no result of the fixtures can say.
func (e *env) seenAt(number int, first, last time.Time) {
	e.T.Helper()
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set first_seen_at = $1, last_seen_at = $2 where number = $3`, first, last, number)
	})
}

// the days, from the first of January and the first of February, that each finding of the fixture of every profile was
// first and last seen, in days: a tie of each, between the handler's and the write's.
var seen = map[string][2]int{
	query: {5, 4}, handler: {3, 6}, save: {3, 6}, build: {9, 1}, names: {1, 9}, token: {7, 2}, loader: {2, 7}, handlerLate: {8, 3}, fetch: {4, 5},
}

// withKnownTimes is the project of the fixture of every profile, its findings seen at the times seen says.
func withKnownTimes(t *testing.T) (*env, map[string]int) {
	t.Helper()
	e, n := withEveryProfile(t)
	january, february := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC)
	for key, days := range seen {
		e.seenAt(n[key], january.AddDate(0, 0, days[0]), february.AddDate(0, 0, days[1]))
	}
	return e, n
}

// expectedOrder is the findings of the queue, by the sort's own words, from what the rows and the times say.
func expectedOrder(t *testing.T, queue findings.Queue, n map[string]int, sort string) []int {
	t.Helper()
	byNumber := map[int]string{}
	for key, number := range n {
		byNumber[number] = key
	}
	rank := func(r findings.FindingRow) int {
		switch r.List {
		case "discarded":
			return 4
		case "unreviewed":
			return 3
		}
		return map[string]int{"high": 0, "medium": 1, "low": 2}[r.Level]
	}
	rows := slices.Clone(queue.Rows)
	slices.SortFunc(rows, func(a, b findings.FindingRow) int {
		first := func(r findings.FindingRow) int { return seen[byNumber[r.Number]][0] }
		last := func(r findings.FindingRow) int { return seen[byNumber[r.Number]][1] }
		var c int
		switch sort {
		case "level":
			c = rank(a) - rank(b)
			if c == 0 {
				c = last(b) - last(a)
			}
		case "first-seen":
			c = first(a) - first(b)
		case "last-seen":
			c = last(b) - last(a)
		case "file":
			c = strings.Compare(a.File, b.File)
			if c == 0 {
				c = a.Line - b.Line
			}
		}
		if c == 0 {
			c = a.Number - b.Number
		}
		return c
	})
	out := make([]int, len(rows))
	for i, r := range rows {
		out[i] = r.Number
	}
	return out
}

func TestTheSortsOrderTheQueueAsTheirWordsSay(t *testing.T) {
	e, n := withKnownTimes(t)
	every := e.queue(everything)
	for _, sort := range sorts {
		t.Run(sort, func(t *testing.T) {
			got := numbersOf(e.queueSorted(everything, sort))
			if want := expectedOrder(t, every, n, sort); !slices.Equal(got, want) {
				t.Errorf("by %s the queue runs %v, want %v", sort, got, want)
			}
		})
	}

	// The default is the level's order, which 0.1.0's own test holds; and by file the order is the bytes' of the path.
	if got, want := numbersOf(e.queue(everything)), numbersOf(e.queueSorted(everything, "level")); !slices.Equal(got, want) {
		t.Errorf("with no sort the queue runs %v, want the level's %v", got, want)
	}
	files := make([]string, 0, 9)
	for _, r := range e.queueSorted(everything, "file").Rows {
		files = append(files, r.File)
	}
	if !slices.IsSorted(files) {
		t.Errorf("by file the paths run %v, want them in byte order", files)
	}
	// Each row says when it was first seen, the first run that found it and how many runs held it.
	for _, r := range e.queueSorted(everything, "first-seen").Rows {
		want := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, seen[keyOf(r)][0])
		if !r.FirstSeen.Equal(want) {
			t.Errorf("%s was first seen %v, want %v", keyOf(r), r.FirstSeen, want)
		}
	}
	if rec, _ := e.queueAt(url.Values{"sort": {"newest"}}); rec.Code != http.StatusUnprocessableEntity || platformtest.ProblemOf(t, rec)["code"] != "request.invalid" {
		t.Errorf("a sort that does not exist answered %d %q, want 422 request.invalid", rec.Code, rec.Body)
	}
}

func TestACursorWalksEverySortWithoutRepeatOrGap(t *testing.T) {
	e, _ := withKnownTimes(t)
	for _, sort := range sorts {
		t.Run(sort, func(t *testing.T) {
			whole := numbersOf(e.queueSorted(everything, sort))
			var joined []int
			cursor := ""
			for page := 0; page < 10; page++ {
				params := url.Values{"q": {everything}, "sort": {sort}, "limit": {"3"}}
				if cursor != "" {
					params.Set("cursor", cursor)
				}
				rec, queue := e.queueAt(params)
				if rec.Code != http.StatusOK {
					t.Fatalf("page %d answered %d %q", page, rec.Code, rec.Body)
				}
				if len(queue.Rows) > 3 {
					t.Fatalf("page %d holds %d rows, want at most 3", page, len(queue.Rows))
				}
				joined = append(joined, numbersOf(queue)...)
				if cursor = queue.Next; cursor == "" {
					break
				}
			}
			if !slices.Equal(joined, whole) {
				t.Errorf("by %s the pages of 3 run %v, want the whole page's %v: no repeat, no gap", sort, joined, whole)
			}
		})
	}
}

func TestACursorOfAnotherSortIsRefused(t *testing.T) {
	const title = "The request is not valid: cursor: it is not one this platform gave."
	e, _ := withKnownTimes(t)
	given := map[string]string{}
	for _, sort := range sorts {
		_, queue := e.queueAt(url.Values{"q": {everything}, "sort": {sort}, "limit": {"2"}})
		if queue.Next == "" {
			t.Fatalf("a page of 2 by %s has no next", sort)
		}
		given[sort] = queue.Next
	}
	for _, from := range sorts {
		for _, to := range sorts {
			rec, _ := e.queueAt(url.Values{"q": {everything}, "sort": {to}, "limit": {"2"}, "cursor": {given[from]}})
			if from == to {
				if rec.Code != http.StatusOK {
					t.Errorf("a %s cursor read by %s answered %d %q, want 200", from, to, rec.Code, rec.Body)
				}
				continue
			}
			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" || problem["title"] != title {
				t.Errorf("a %s cursor read by %s answered %d %v, want 422 %q", from, to, rec.Code, problem, title)
			}
		}
	}
	// The cursor says its sort, the page's keys and a path, which may hold a colon.
	text, err := base64.RawURLEncoding.DecodeString(given["file"])
	if err != nil || !strings.HasPrefix(string(text), "file:0:0:") || strings.Count(string(text), ":") != 5 {
		t.Errorf("the file cursor is %q, want file:0:0:<path>:<line>:<number>", text)
	}

	// The schema holds a cursor to 4,096 characters: one of 4,096 is read and refused as no cursor of this platform's, and one
	// of 4,097 is refused by the schema, before the platform reads it.
	rec, _ := e.queueAt(url.Values{"cursor": {strings.Repeat("a", 4096)}})
	if problem := platformtest.ProblemOf(t, rec); rec.Code != http.StatusUnprocessableEntity || problem["title"] != title {
		t.Errorf("a cursor of 4,096 characters answered %d %v, want 422 %q", rec.Code, problem, title)
	}
	rec, _ = e.queueAt(url.Values{"cursor": {strings.Repeat("a", 4097)}})
	if problem := platformtest.ProblemOf(t, rec); rec.Code != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" ||
		problem["title"] == title || !strings.Contains(problem["title"].(string), "cursor") {
		t.Errorf("a cursor of 4,097 characters answered %d %v, want 422 request.invalid from the schema", rec.Code, problem)
	}
}
