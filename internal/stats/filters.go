package stats

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
)

// The words the aggregates write, which the queue reads: a count's filter is built from these, from values the
// server validated (a slug, a profile's id, a run's number) and from a folder's path, never from text a request's
// query holds. The path is a result's text: queueOf holds it to what one word can carry, so that it adds no word.
const (
	wordOpen            = "status:open"
	wordAnyStatus       = "status:all"
	wordAnyJudgement    = "judgement:all"
	wordUndecided       = "judgement:undecided"
	wordTrue            = "judgement:true"
	wordFalse           = "judgement:false"
	wordNotExploitable  = "judgement:not-exploitable"
	wordUnreviewed      = "list:unreviewed"
	wordKept            = "list:kept"
	sortFirstSeen       = "first-seen"
	profileWord         = "profile:"
	folderWord          = "folder:"
	levelWord           = "level:"
	newWord             = "new:"
	wordProposed        = "identity:proposed"
	wordAnySuppression  = "suppression:all"
	wordSuppressed      = "suppression:suppressed"
	allProfilesAreAWord = "profile:all"
)

// queueOf is the queue at the words given, for a project, or for every project when it is empty: the one place
// a count's filter is written. It is none when a word's value holds white space or a colon, or is empty, when
// a word says "every profile" by naming the profile all, and when the line is longer than the API takes, which
// a folder's path can make it: a filter that does not say what it counts is no filter, and a wrong one is worse.
func queueOf(project string, words ...string) *QueueFilter {
	for _, word := range words {
		_, value, found := strings.Cut(word, ":")
		if !found || value == "" || strings.ContainsFunc(value, unicode.IsSpace) || strings.Contains(value, ":") || word == allProfilesAreAWord {
			return nil
		}
	}
	q := strings.Join(words, " ")
	if utf8.RuneCountInString(q) > findings.MaxLine {
		return nil
	}
	return &QueueFilter{Project: project, Q: q}
}

// queueSortedOf is queueOf in an order.
func queueSortedOf(project, sort string, words ...string) *QueueFilter {
	filter := queueOf(project, words...)
	if filter != nil {
		filter.Sort = sort
	}
	return filter
}

// OpenQueue is the queue of a project's open findings, whatever their judgement, the suppressed among them.
func OpenQueue(project string) *QueueFilter { return queueOf(project, openAllWords()...) }

// SuppressedQueue is the queue of a project's open findings that are suppressed.
func SuppressedQueue(project string) *QueueFilter {
	return queueOf(project, openWords("", wordSuppressed)...)
}

// UndecidedQueue is the queue of a project's open undecided findings.
func UndecidedQueue(project string) *QueueFilter {
	return queueOf(project, openWords(wordUndecided)...)
}

// ProfileOpenQueue is the queue of a project's open findings of a profile, the suppressed among them.
func ProfileOpenQueue(project, profile string) *QueueFilter {
	return queueOf(project, openAllWords(profileWord+profile)...)
}

// ageWords is the word that lists the findings of an age: the days it begins at, a hyphen and the days it ends
// at, which the last bin leaves out: age:8-30, age:91-.
func ageWords(from int, to *int) string {
	if to == nil {
		return "age:" + strconv.Itoa(from) + "-"
	}
	return "age:" + strconv.Itoa(from) + "-" + strconv.Itoa(*to)
}
