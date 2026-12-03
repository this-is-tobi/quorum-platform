package findings

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

// The words of a filter, and what each takes.
const (
	wordStatus    = "status"
	wordJudgement = "judgement"
	wordProfile   = "profile"
	wordList      = "list"
	wordFile      = "file"
	all           = "all"
)

// Filter is a queue's filter line as the platform reads it. The zero value of a field is its default when
// the person said nothing: the open findings, the undecided ones, of every profile; the kept and the
// unreviewed ones, which hides the discarded; every file; and no free text.
type Filter struct {
	// Status is open, resolved or all.
	Status string
	// Judgement is undecided, true, false, not-exploitable or all. An expired not exploitable judgement is undecided.
	Judgement string
	// Profile is a profile's id, empty for every profile.
	Profile string
	// List is kept, discarded, unreviewed or all, and empty for the kept and the unreviewed findings.
	List string
	// File is part of a file's path, empty for every file.
	File string
	// Text are the words of free text, each of which a finding's file, category, rule, function or summary holds.
	Text []string
}

// keyed is a word of the line that names a filter: a key of letters, digits, underscores and hyphens, a colon
// and what follows it. A word that has a colon after something else, such as a path and a line, is free text.
var keyed = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*):(.*)$`)

// values are what each word takes, other than a profile's id and a file's path.
var values = map[string][]string{
	wordStatus:    {"open", "resolved", all},
	wordJudgement: {"undecided", "true", "false", "not-exploitable", all},
	wordList:      {"kept", "discarded", "unreviewed", all},
}

func unknown(word string) *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "filter.unknown",
		"Unknown filter "+word+": use "+wordStatus+", "+wordJudgement+", "+wordProfile+", "+wordList+" or "+wordFile+".")
}

func unsuitable(word string) *problem.Problem {
	var takes string
	switch word {
	case wordProfile:
		takes = "a profile's id or all"
	case wordFile:
		takes = "part of a file's path"
	default:
		takes = strings.Join(values[word][:len(values[word])-1], ", ") + " or " + all
	}
	return problem.New(http.StatusUnprocessableEntity, "filter.invalid", "Filter "+word+" takes "+takes+".")
}

// unreadable is the answer to a line the database cannot keep as the text of a word: it holds U+0000, which
// a text cannot, or bytes that are no UTF-8.
func unreadable() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "filter.invalid", "The filter line may not hold U+0000 or bytes that are no text.")
}

// ParseFilter reads the filter line as the person typed it, the one parser of it: the web app sends the text
// and parses nothing. The line is words separated by white space, each a filter, `status:open` or
// `judgement:undecided`, or free text. A filter said twice is the last one said. A word that names a filter
// the platform does not have is a *problem.Problem, 422 filter.unknown, whose title names the word and the five
// that exist, and a value a filter does not take, or a line that holds U+0000 or bytes that are no text, is 422
// filter.invalid: each word is handed to the database as text, which holds neither.
func ParseFilter(text string) (Filter, error) {
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return Filter{}, unreadable()
	}
	f := Filter{Status: "open", Judgement: "undecided"}
	for _, word := range strings.Fields(text) {
		m := keyed.FindStringSubmatch(word)
		if m == nil {
			f.Text = append(f.Text, word)
			continue
		}
		key, value := m[1], m[2]
		switch key {
		case wordStatus, wordJudgement, wordList:
			if !slices.Contains(values[key], value) {
				return Filter{}, unsuitable(key)
			}
		case wordProfile, wordFile:
			if value == "" {
				return Filter{}, unsuitable(key)
			}
		default:
			return Filter{}, unknown(key)
		}
		switch key {
		case wordStatus:
			f.Status = value
		case wordJudgement:
			f.Judgement = value
		case wordList:
			f.List = value
		case wordProfile:
			f.Profile = value
			if value == all {
				f.Profile = ""
			}
		case wordFile:
			f.File = value
		}
	}
	return f, nil
}
