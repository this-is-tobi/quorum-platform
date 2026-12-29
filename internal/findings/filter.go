package findings

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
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
	wordFolder    = "folder"
	wordLevel     = "level"
	wordRun       = "run"
	wordNew       = "new"
	wordAge       = "age"
	wordProject   = "project"
	wordIdentity  = "identity"
	wordSuppress  = "suppression"
	all           = "all"
	proposed      = "proposed"
	none          = "none"
	suppressed    = "suppressed"
)

// MaxLine is the most characters the API takes for a filter line, which each operation that reads one states as the
// maxLength of its q. The aggregates write no filter longer than this.
const MaxLine = 500

// maxAgeDays is the oldest age a filter may name, in whole days: a hundred years, past anything a project holds.
const maxAgeDays = 36500

// Filter is a queue's filter line as the platform reads it. The zero value of a field is its default when
// the person said nothing: the open findings, the undecided ones, of every profile; the kept and the
// unreviewed ones, which hides the discarded; every file, in every folder; no free text; and the findings that are not
// suppressed.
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
	// Folder is the folder a file sits in, exactly, "." for the repository's root; empty for every folder.
	Folder string
	// Text are the words of free text, each of which a finding's file, category, rule, function or summary holds.
	Text []string
	// Level is high, medium or low for a kept finding of that confidence, or unreviewed for the list of that name; empty for any.
	Level string
	// Run is the number of a run whose occurrence of a finding keeps it in the list; none for any finding.
	Run *int32
	// New is the number of the run that found a finding first; none for any finding.
	New *int32
	// AgeFrom and AgeTo bound a finding's age in whole days since it was first seen, inclusive; none for no bound.
	AgeFrom, AgeTo *int32
	// Project is a project's slug, which only the queue across projects reads: it lists that project, archived or not.
	// Empty for every active project.
	Project string
	// Identity is proposed for the findings with a proposal that waits for a person's answer, on either side of it; empty for any.
	Identity string
	// Suppression is suppressed for the findings whose suppression holds, or all for those and the others; empty for the findings that
	// are not suppressed, as a person says none. A suppression whose days are over holds no more.
	Suppression string
}

// keyed is a word of the line that names a filter: a key of letters, digits, underscores and hyphens, a colon
// and what follows it. A word that has a colon after something else, such as a path and a line, is free text.
var keyed = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*):(.*)$`)

// values are what each word takes, other than a profile's id and a path.
var values = map[string][]string{
	wordStatus:    {"open", "resolved", all},
	wordJudgement: {"undecided", "true", "false", "not-exploitable", all},
	wordList:      {"kept", "discarded", "unreviewed", all},
	wordLevel:     {"high", "medium", "low", "unreviewed"},
	wordIdentity:  {proposed},
	wordSuppress:  {none, suppressed, all},
}

// number is the digits of a run's number or an age's days, and nothing else: no sign, no space, no exponent.
var number = regexp.MustCompile(`^[0-9]{1,9}$`)

// ageShape is an age's bounds: the days it begins at, a hyphen and the days it ends at, which a range with no end leaves out.
var ageShape = regexp.MustCompile(`^([0-9]{1,9})-([0-9]{1,9})?$`)

// unknown is the refusal of a word the platform has no filter of: it lists the words that exist, which across projects
// holds one more.
func unknown(word string, across bool) *problem.Problem {
	last := ", " + wordAge + ", " + wordIdentity + " or " + wordSuppress + "."
	if across {
		last = ", " + wordAge + ", " + wordIdentity + ", " + wordSuppress + " or " + wordProject + "."
	}
	return problem.New(http.StatusUnprocessableEntity, "filter.unknown",
		"Unknown filter "+word+": use "+wordStatus+", "+wordJudgement+", "+wordProfile+", "+wordList+", "+wordFile+", "+
			wordFolder+", "+wordLevel+", "+wordRun+", "+wordNew+last)
}

func unsuitable(word string) *problem.Problem {
	var takes string
	switch word {
	case wordProfile:
		takes = "a profile's id or all"
	case wordFile:
		takes = "part of a file's path"
	case wordFolder:
		takes = "a folder's path, or . for the root"
	case wordLevel:
		takes = "high, medium, low or unreviewed"
	case wordRun, wordNew:
		takes = "a run's number"
	case wordAge:
		takes = "<from>-<to> in days, or <from>- for no end"
	case wordProject:
		takes = "a project's slug"
	case wordIdentity:
		takes = proposed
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

// ParseFilter reads the filter line of a project's queue as the person typed it, the one parser of it: the web app
// sends the text and parses nothing. The line is words separated by white space, each a filter, `status:open` or
// `judgement:undecided`, or free text. A filter said twice is the last one said. A word that names a filter
// the platform does not have is a *problem.Problem, 422 filter.unknown, whose title names the word and the twelve
// that exist, and a value a filter does not take, or a line that holds U+0000 or bytes that are no text, is 422
// filter.invalid: each word is handed to the database as text, which holds neither.
func ParseFilter(text string) (Filter, error) { return parse(text, false) }

// ParseOrgFilter reads the filter line of the queue across projects: the words of a project's queue, and project.
func ParseOrgFilter(text string) (Filter, error) { return parse(text, true) }

func parse(text string, across bool) (Filter, error) {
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
		case wordStatus, wordJudgement, wordList, wordLevel, wordIdentity, wordSuppress:
			if !slices.Contains(values[key], value) {
				return Filter{}, unsuitable(key)
			}
		case wordProfile, wordFile, wordFolder:
			if value == "" {
				return Filter{}, unsuitable(key)
			}
		case wordRun, wordNew:
			if _, ok := runNumber(value); !ok {
				return Filter{}, unsuitable(key)
			}
		case wordAge:
			if _, _, ok := ageBounds(value); !ok {
				return Filter{}, unsuitable(key)
			}
		case wordProject:
			if !across {
				return Filter{}, unknown(key, across)
			}
			if value == "" {
				return Filter{}, unsuitable(key)
			}
		default:
			return Filter{}, unknown(key, across)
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
		case wordFolder:
			f.Folder = value
		case wordLevel:
			f.Level = value
		case wordRun:
			f.Run = runPointer(value)
		case wordNew:
			f.New = runPointer(value)
		case wordAge:
			f.AgeFrom, f.AgeTo, _ = ageBounds(value)
		case wordProject:
			f.Project = value
		case wordIdentity:
			f.Identity = value
		case wordSuppress:
			f.Suppression = value
			if value == none {
				f.Suppression = ""
			}
		}
	}
	return f, nil
}

// runNumber reads a run's number, which is at least 1.
func runNumber(value string) (int32, bool) {
	if !number.MatchString(value) {
		return 0, false
	}
	n, err := strconv.ParseInt(value, 10, 32)
	return int32(n), err == nil && n >= 1
}

func runPointer(value string) *int32 {
	n, _ := runNumber(value)
	return &n
}

// ageBounds reads <from>-<to>, or <from>- for no end, in whole days: from is no more than to, and to is no more than
// the oldest age a filter names.
func ageBounds(value string) (from, to *int32, ok bool) {
	m := ageShape.FindStringSubmatch(value)
	if m == nil {
		return nil, nil, false
	}
	low, err := strconv.ParseInt(m[1], 10, 32)
	if err != nil || low > maxAgeDays {
		return nil, nil, false
	}
	start := int32(low)
	if m[2] == "" {
		return &start, nil, true
	}
	high, err := strconv.ParseInt(m[2], 10, 32)
	if err != nil || high > maxAgeDays || high < low {
		return nil, nil, false
	}
	end := int32(high)
	return &start, &end, true
}
