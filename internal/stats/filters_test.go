package stats

import (
	"strings"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
)

func TestAgeWordsWritesTheRangeTheBinsOpen(t *testing.T) {
	to := func(n int) *int { return &n }
	for _, tc := range []struct {
		from int
		to   *int
		want string
	}{
		{0, to(7), "age:0-7"}, {8, to(30), "age:8-30"}, {31, to(90), "age:31-90"}, {91, nil, "age:91-"}, {14, nil, "age:14-"},
	} {
		if got := ageWords(tc.from, tc.to); got != tc.want {
			t.Errorf("ageWords(%d, %v) = %q, want %q", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestQueueOfWritesTheFilterOrNoneAtAll(t *testing.T) {
	if got := queueOf("alpha", "status:open", "judgement:undecided"); got == nil || got.Project != "alpha" || got.Q != "status:open judgement:undecided" || got.Sort != "" {
		t.Errorf("queueOf = %+v, want the project's queue at the words joined", got)
	}
	if got := queueOf("", "status:all"); got == nil || got.Project != "" {
		t.Errorf("queueOf with no project = %+v, want the queue across projects", got)
	}
	// The most the API takes for a line is counted in characters, not bytes.
	longest := strings.Repeat("é", findings.MaxLine-len("folder:"))
	if got := queueOf("alpha", "folder:"+longest); got == nil {
		t.Errorf("queueOf of a line of %d characters is none, want the filter: the API takes it", findings.MaxLine)
	}
	for name, words := range map[string][]string{
		"a value with a space":        {"status:open", "profile:two words"},
		"a value with a tab":          {"profile:a\tb"},
		"a value with a colon":        {"profile:a:b"},
		"a value that is empty":       {"profile:"},
		"a word that is no filter":    {"open"},
		"every profile named as one":  {"profile:all"},
		"a value of white space only": {"file: "},
		"a no-break space in a value": {"profile:a" + string(rune(0xA0)) + "b"},
		"a line the API takes not":    {"folder:" + longest + "é"},
	} {
		if got := queueOf("alpha", words...); got != nil {
			t.Errorf("queueOf(%s) = %+v, want none: a filter that does not say what it counts is no filter", name, got)
		}
	}
}

// Every word the aggregates write is one the queue parses: a count whose filter the queue refuses is a link to an error.
func TestEveryWordTheAggregatesWriteIsOneTheQueueParses(t *testing.T) {
	for _, line := range []string{
		wordOpen, wordAnyStatus, wordAnyJudgement, wordUndecided, wordTrue, wordFalse, wordNotExploitable, wordUnreviewed, wordKept,
		folderWord + "src/a", folderWord + ".", profileWord + "security", levelWord + "high", levelWord + "unreviewed", newWord + "16", ageWords(8, nil), ageWords(0, new(7)),
	} {
		if _, err := findings.ParseFilter(line); err != nil {
			t.Errorf("the queue refuses %q, which the aggregates write: %v", line, err)
		}
	}
}
