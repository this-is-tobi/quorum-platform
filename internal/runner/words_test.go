package runner

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// full is a commit id of 40 characters made of the letter, and padded one of 40 that starts with the prefix.
func full(letter string) string { return strings.Repeat(letter, 40) }

func padded(prefix string) string { return prefix + strings.Repeat("0", 40-len(prefix)) }

func TestSourceWordsAreTheWebAppsFiveKinds(t *testing.T) {
	object := "sha1"
	for _, tc := range []struct {
		name   string
		source map[string]any
		words  string
	}{
		{"a diff", map[string]any{"kind": "diff"}, "a diff"},
		{"a range", map[string]any{"kind": "range", "base": full("a"), "mergeBase": full("b"), "head": full("c"), "objectFormat": object}, "range aaaaaaa...ccccccc"},
		{"local changes at a commit", map[string]any{"kind": "local", "head": full("d"), "objectFormat": object}, "local changes at ddddddd"},
		{"local changes before a first commit", map[string]any{"kind": "local", "head": nil, "objectFormat": object}, "local changes before a first commit"},
		{"staged changes at a commit", map[string]any{"kind": "staged", "head": full("e"), "objectFormat": object}, "staged changes at eeeeeee"},
		{"staged changes before a first commit", map[string]any{"kind": "staged", "head": nil, "objectFormat": object}, "staged changes before a first commit"},
		{"one path", map[string]any{"kind": "paths", "commit": full("f"), "paths": []any{"."}, "skips": true, "objectFormat": object}, "1 path at fffffff"},
		{"several paths", map[string]any{"kind": "paths", "commit": full("f"), "paths": []any{"src", "docs", "web"}, "skips": false, "objectFormat": object}, "3 paths at fffffff"},
		{"a kind a later release adds", map[string]any{"kind": "image", "digest": "sha256:abc"}, "a source this platform cannot describe"},
		{"the empty source of a run nothing was read of", map[string]any{}, "a source this platform cannot describe"},
		{"no source at all", nil, "a source this platform cannot describe"},
		{"a range whose head is no text", map[string]any{"kind": "range", "base": full("a"), "head": 7}, "a source this platform cannot describe"},
		{"local changes that name no head", map[string]any{"kind": "local"}, "a source this platform cannot describe"},
		{"paths that are no list", map[string]any{"kind": "paths", "commit": full("f"), "paths": "src"}, "a source this platform cannot describe"},
		{"a commit shorter than seven characters", map[string]any{"kind": "range", "base": "abc", "head": "def"}, "range abc...def"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := SourceWords(tc.source); got != tc.words {
				t.Errorf("SourceWords(%v) = %q, want %q", tc.source, got, tc.words)
			}
		})
	}
}

func TestProfileWordsCountWhatTheProfileKept(t *testing.T) {
	for _, tc := range []struct {
		name    string
		profile ProfileCounts
		words   string
	}{
		{"nothing kept", ProfileCounts{Profile: "security"}, "security: nothing kept"},
		{"nothing kept, though findings were discarded", ProfileCounts{Profile: "security", Discarded: 4, Unreviewed: 1}, "security: nothing kept"},
		{"all new", ProfileCounts{Profile: "code-review", Kept: 1, New: 1}, "code-review: 1 kept (new)"},
		{"several, all new", ProfileCounts{Profile: "code-review", Kept: 3, New: 3}, "code-review: 3 kept (new)"},
		{"all seen before", ProfileCounts{Profile: "security", Kept: 2, Seen: 2}, "security: 2 kept (seen before)"},
		{"some of each", ProfileCounts{Profile: "security", Kept: 2, New: 1, Seen: 1}, "security: 2 kept (1 new, 1 seen before)"},
		{"counts the platform could not split", ProfileCounts{Profile: "security", Kept: 2}, "security: 2 kept (0 new, 0 seen before)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ProfileWords(tc.profile); got != tc.words {
				t.Errorf("ProfileWords(%+v) = %q, want %q", tc.profile, got, tc.words)
			}
		})
	}
}

const address = "https://platform.example.com/projects/acme-payments/runs/17"

// rangeSource is the source of Decision 12's example.
func rangeSource() map[string]any {
	return map[string]any{"kind": "range", "base": padded("1f3a9c2"), "mergeBase": full("2"), "head": padded("7b2e4d0"), "objectFormat": "sha1"}
}

func TestTheRunLinesAreTheDesigns(t *testing.T) {
	read := func(edit func(*Outcome)) Outcome {
		o := Outcome{
			Run:     RunRef{Number: 17, QuorumVersion: "0.19.0", View: "full", Source: rangeSource()},
			Project: ProjectRef{Slug: "acme-payments", Name: "acme/payments"},
			Status:  "read",
			Profiles: []ProfileCounts{
				{Profile: "security", Kept: 2, New: 1, Seen: 1},
				{Profile: "code-review", Kept: 1, New: 1},
			},
		}
		if edit != nil {
			edit(&o)
		}
		return o
	}
	head := "submitted run #17 of acme/payments: range 1f3a9c2...7b2e4d0, quorum 0.19.0, a full result"
	link := "  " + address
	for _, tc := range []struct {
		name    string
		outcome Outcome
		lines   []string
	}{
		{"Decision 12's example", read(nil), []string{
			head, "  security: 2 kept (1 new, 1 seen before) · code-review: 1 kept (new) · no gap", link,
		}},
		{"nothing kept", read(func(o *Outcome) { o.Profiles = []ProfileCounts{{Profile: "security"}} }), []string{
			head, "  security: nothing kept · no gap", link,
		}},
		{"all new", read(func(o *Outcome) { o.Profiles = []ProfileCounts{{Profile: "security", Kept: 2, New: 2}} }), []string{
			head, "  security: 2 kept (new) · no gap", link,
		}},
		{"all seen before", read(func(o *Outcome) { o.Profiles = []ProfileCounts{{Profile: "security", Kept: 2, Seen: 2}} }), []string{
			head, "  security: 2 kept (seen before) · no gap", link,
		}},
		{"one gap", read(func(o *Outcome) { o.Gaps = 1 }), []string{
			head, "  security: 2 kept (1 new, 1 seen before) · code-review: 1 kept (new) · 1 gap", link,
		}},
		{"three gaps", read(func(o *Outcome) { o.Gaps = 3 }), []string{
			head, "  security: 2 kept (1 new, 1 seen before) · code-review: 1 kept (new) · 3 gaps", link,
		}},
		{"a public view", read(func(o *Outcome) { o.Run.View = "public" }), []string{
			"submitted run #17 of acme/payments: range 1f3a9c2...7b2e4d0, quorum 0.19.0, a public view",
			"  security: 2 kept (1 new, 1 seen before) · code-review: 1 kept (new) · no gap", link,
		}},
		{"no profile", read(func(o *Outcome) { o.Profiles = nil }), []string{head, "  no gap", link}},
		{"a source the platform cannot describe", read(func(o *Outcome) { o.Run.Source = map[string]any{"kind": "image"} }), []string{
			"submitted run #17 of acme/payments: a source this platform cannot describe, quorum 0.19.0, a full result",
			"  security: 2 kept (1 new, 1 seen before) · code-review: 1 kept (new) · no gap", link,
		}},
		// The platform's note begins with the words the line says itself, and no line says them twice.
		{"a result stored unread, whose note begins as the line does", stored("Stored, not read: quorum 9.0.0 is newer than this platform."),
			[]string{"stored run #17 of acme/payments, not read: quorum 9.0.0 is newer than this platform.", link}},
		{"a note that begins as the line does, in another case", stored("STORED, NOT READ:   quorum 9.0.0 is newer than this platform."),
			[]string{"stored run #17 of acme/payments, not read: quorum 9.0.0 is newer than this platform.", link}},
		{"a note that is only the words the line says", stored("Stored, not read:"), []string{"stored run #17 of acme/payments, not read", link}},
		{"a note of other words", stored("Quorum 9.0.0 is newer than this platform."),
			[]string{"stored run #17 of acme/payments, not read: Quorum 9.0.0 is newer than this platform.", link}},
		{"a note that has the words further on", stored("The result is stored, not read: it waits for an update."),
			[]string{"stored run #17 of acme/payments, not read: The result is stored, not read: it waits for an update.", link}},
		{"a result stored unread, with no note", Outcome{
			Run: RunRef{Number: 17}, Project: ProjectRef{Slug: "acme-payments", Name: "acme/payments"}, Status: "stored-unread",
		}, []string{"stored run #17 of acme/payments, not read", link}},
		{"bytes that are a run already", Outcome{
			Run:     RunRef{Number: 17, QuorumVersion: "0.19.0", View: "full", Source: rangeSource()},
			Project: ProjectRef{Slug: "acme-payments", Name: "acme/payments"}, Status: "duplicate",
		}, []string{"already submitted: run #17 of acme/payments holds these exact bytes", link}},
		{"a project that has no name in the answer", read(func(o *Outcome) { o.Project = ProjectRef{Slug: "acme-payments"} }), []string{
			"submitted run #17 of acme-payments: range 1f3a9c2...7b2e4d0, quorum 0.19.0, a full result",
			"  security: 2 kept (1 new, 1 seen before) · code-review: 1 kept (new) · no gap", link,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := runLines(tc.outcome, "acme-payments", address)
			if !ok || !reflect.DeepEqual(got, tc.lines) {
				t.Errorf("the lines are %q (%v), want %q", got, ok, tc.lines)
			}
		})
	}
}

// stored is the outcome of a result stored unread, with the note the platform gave.
func stored(note string) Outcome {
	return Outcome{
		Run:     RunRef{Number: 17, QuorumVersion: "9.0.0"},
		Project: ProjectRef{Slug: "acme-payments", Name: "acme/payments"},
		Status:  "stored-unread", Note: note,
	}
}

func TestADurationIsWrittenAsQuorumWritesOne(t *testing.T) {
	// The cases of quorum's own durationText, so that a time reads the same in the runner's line and in quorum's.
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{
		{-5 * time.Millisecond, "0.0s"},
		{0, "0.0s"},
		{300 * time.Millisecond, "0.3s"},
		{850 * time.Millisecond, "0.9s"},
		{999 * time.Millisecond, "1.0s"},
		{4300 * time.Millisecond, "4.3s"},
		{9949 * time.Millisecond, "9.9s"},
		{9950 * time.Millisecond, "10s"},
		{30 * time.Second, "30s"},
		{42400 * time.Millisecond, "42s"},
		{59500 * time.Millisecond, "1m00s"},
		{59950 * time.Millisecond, "1m00s"},
		{time.Minute, "1m00s"},
		{2 * time.Minute, "2m00s"},
		{5 * time.Minute, "5m00s"},
		{134 * time.Second, "2m14s"},
		{468 * time.Second, "7m48s"},
		{3729 * time.Second, "1h02m09s"},
		{24 * time.Hour, "24h00m00s"},
	} {
		if got := DurationWords(tc.d); got != tc.want {
			t.Errorf("DurationWords(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestAnOutcomeThatIsNoneOfTheThreeStatusesHasNoLines(t *testing.T) {
	for _, status := range []string{"", "refused", "queued"} {
		if lines, ok := runLines(Outcome{Run: RunRef{Number: 1}, Status: status}, "acme-payments", address); ok {
			t.Errorf("status %q has the lines %q, want none", status, lines)
		}
	}
	if lines, ok := runLines(Outcome{Status: "read"}, "acme-payments", address); ok {
		t.Errorf("a run with no number has the lines %q, want none", lines)
	}
}

func TestTheRunsAddressIsMadeOfTheOriginAndTheSlugAlone(t *testing.T) {
	for _, tc := range []struct{ origin, slug, want string }{
		{"https://platform.example.com", "acme-payments", "https://platform.example.com/projects/acme-payments/runs/17"},
		{"http://127.0.0.1:8080", "a.b_c", "http://127.0.0.1:8080/projects/a.b_c/runs/17"},
	} {
		if got := runAddress(tc.origin, tc.slug, 17); got != tc.want {
			t.Errorf("runAddress(%q, %q) = %q, want %q", tc.origin, tc.slug, got, tc.want)
		}
	}
}
