package runner

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The statuses of an upload's outcome the runner reads, as the platform's API writes them.
const (
	statusRead         = "read"
	statusStoredUnread = "stored-unread"
	statusDuplicate    = "duplicate"
)

// Outcome is what an upload came to, as the platform answers it: the members the runner reads of its API's Outcome.
// The runner keeps its own copy of the shape, since it links the standard library alone, and a test holds each member
// it names to the one the API writes.
type Outcome struct {
	Run      RunRef          `json:"run"`
	Project  ProjectRef      `json:"project"`
	Status   string          `json:"status"`
	Gaps     int             `json:"gaps"`
	Profiles []ProfileCounts `json:"profiles"`
	Note     string          `json:"note"`
}

// RunRef says which run an upload is, and what it is.
type RunRef struct {
	Number        int            `json:"number"`
	QuorumVersion string         `json:"quorumVersion"`
	View          string         `json:"view"`
	Source        map[string]any `json:"source"`
}

// ProjectRef names the project beside what is said of it: its slug and the name people read.
type ProjectRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// ProfileCounts is what a run holds of one profile.
type ProfileCounts struct {
	Profile    string `json:"profile"`
	Kept       int    `json:"kept"`
	New        int    `json:"new"`
	Seen       int    `json:"seen"`
	Unreviewed int    `json:"unreviewed"`
	Discarded  int    `json:"discarded"`
}

// separator is what the lines put between the parts of a line, as the web app's lines do.
const separator = " · "

// runLines are the lines a result's outcome prints, before any is made inert, and false when the outcome is none the
// runner can describe: a run with no number, or a status it does not know. The address is the run's page.
//
// A read run says what it came to in three lines (the run, what each profile kept and whether the result lists a gap,
// and where to read it), and a result stored unread or that was a run already says it in two.
func runLines(o Outcome, slug, address string) ([]string, bool) {
	if o.Run.Number < 1 {
		return nil, false
	}
	name := o.Project.Name
	if name == "" {
		name = slug
	}
	link := "  " + address
	switch o.Status {
	case statusRead:
		view := "a full result"
		if o.Run.View == "public" {
			view = "a public view"
		}
		head := fmt.Sprintf("submitted run #%d of %s: %s, quorum %s, %s", o.Run.Number, name, SourceWords(o.Run.Source), o.Run.QuorumVersion, view)
		counts := make([]string, 0, len(o.Profiles)+1)
		for _, p := range o.Profiles {
			counts = append(counts, ProfileWords(p))
		}
		counts = append(counts, gapWords(o.Gaps))
		return []string{head, "  " + strings.Join(counts, separator), link}, true
	case statusStoredUnread:
		head := fmt.Sprintf("stored run #%d of %s, not read", o.Run.Number, name)
		if note := withoutStoredWords(o.Note); note != "" {
			head += ": " + note
		}
		return []string{head, link}, true
	case statusDuplicate:
		return []string{fmt.Sprintf("already submitted: run #%d of %s holds these exact bytes", o.Run.Number, name), link}, true
	}
	return nil, false
}

// DurationWords is a duration as quorum writes one: one decimal of a second under ten seconds, then whole seconds,
// with the minutes and the hours it holds, so that the same time reads the same in the two commands' lines:
// `0.9s`, `42s`, `2m00s`, `5m00s`, `1h02m09s`.
func DurationWords(d time.Duration) string {
	if tenths := (max(d, 0) + 50*time.Millisecond) / (100 * time.Millisecond); tenths < 100 {
		return fmt.Sprintf("%d.%ds", tenths/10, tenths%10)
	}
	seconds := int64((d + 500*time.Millisecond) / time.Second)
	hours, minutes, rest := seconds/3600, seconds%3600/60, seconds%60
	switch {
	case hours > 0:
		return fmt.Sprintf("%dh%02dm%02ds", hours, minutes, rest)
	case minutes > 0:
		return fmt.Sprintf("%dm%02ds", minutes, rest)
	}
	return fmt.Sprintf("%ds", rest)
}

// storedWords are the words the platform's note of a result stored unread begins with, which the line says itself.
const storedWords = "Stored, not read:"

// withoutStoredWords is the platform's note without the words the line already says, so that no line says them twice
// whatever the note's case: `quorum 9.0.0 is newer than this platform ...` for the note that begins with them, and
// any other note as it is.
func withoutStoredWords(note string) string {
	note = strings.TrimSpace(note)
	if len(note) >= len(storedWords) && strings.EqualFold(note[:len(storedWords)], storedWords) {
		return strings.TrimSpace(note[len(storedWords):])
	}
	return note
}

// runAddress is the run's page on the platform, which the platform's own routes name: the project's slug under
// /projects, then the run's number. The origin and the slug are what the command line was checked to hold.
func runAddress(origin, slug string, number int) string {
	address, err := url.JoinPath(origin, "projects", slug, "runs", strconv.Itoa(number))
	if err != nil {
		return origin
	}
	return address
}

// ProfileWords is what a profile's line says of it: `security: 2 kept (1 new, 1 seen before)`, `(new)` when every
// finding it kept is new, `(seen before)` when none is, and `nothing kept` for a profile that kept none.
func ProfileWords(p ProfileCounts) string {
	if p.Kept == 0 {
		return p.Profile + ": nothing kept"
	}
	var origin string
	switch {
	case p.New == p.Kept:
		origin = "new"
	case p.Seen == p.Kept:
		origin = "seen before"
	default:
		origin = fmt.Sprintf("%d new, %d seen before", p.New, p.Seen)
	}
	return fmt.Sprintf("%s: %d kept (%s)", p.Profile, p.Kept, origin)
}

// gapWords is whether the result lists a gap, in the web app's words: `no gap`, `1 gap`, `3 gaps`.
func gapWords(gaps int) string {
	if gaps == 0 {
		return "no gap"
	}
	return plural(gaps, "gap")
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

const unknownSource = "a source this platform cannot describe"

// SourceWords is where a review's diff came from, as the web app's sourceWords says it: `range <base>...<head>`,
// `<n> path(s) at <commit>`, `local changes at <head>` or `local changes before a first commit`, the same for staged
// ones, and `a diff`. A kind a later release adds, and a source that is not shaped as its kind is, are a source the
// runner cannot describe and never an error: the rest of the run is told all the same.
func SourceWords(source map[string]any) string {
	kind, _ := source["kind"].(string)
	switch kind {
	case "diff":
		return "a diff"
	case "range":
		base, okBase := source["base"].(string)
		head, okHead := source["head"].(string)
		if !okBase || !okHead {
			return unknownSource
		}
		return "range " + commitWords(base) + "..." + commitWords(head)
	case "local", "staged":
		head, present := source["head"]
		if !present {
			return unknownSource
		}
		if head == nil {
			return kind + " changes before a first commit"
		}
		commit, ok := head.(string)
		if !ok {
			return unknownSource
		}
		return kind + " changes at " + commitWords(commit)
	case "paths":
		commit, okCommit := source["commit"].(string)
		paths, okPaths := source["paths"].([]any)
		if !okCommit || !okPaths {
			return unknownSource
		}
		return plural(len(paths), "path") + " at " + commitWords(commit)
	}
	return unknownSource
}

// commitWords is a commit as the app shows it: its first seven characters.
func commitWords(commit string) string {
	letters := []rune(commit)
	if len(letters) > 7 {
		letters = letters[:7]
	}
	return string(letters)
}
