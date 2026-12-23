package exports

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"

	"github.com/this-is-tobi/quorum-platform/internal/labels"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

func TestTheIDOfACase(t *testing.T) {
	long := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name, project string
		run, line     int32
		file          string
		number        int32
		want          string
	}{
		{"a file", "acme", 41, 4, "src/app.js", 0, "acme-41-app-4"},
		{"two extensions", "acme", 41, 4, "src/app.spec.ts", 0, "acme-41-app.spec-4"},
		{"no extension", "acme", 1, 4, "Makefile", 0, "acme-1-makefile-4"},
		{"nothing but an extension", "acme", 1, 4, "a/.env", 0, "acme-1-.env-4"},
		{"spaces and another script", "acme", 1, 4, "src/My File " + string(rune(0x00E9)) + string(rune(0x4E2D)) + ".js", 0, "acme-1-my-file----4"},
		{"a second of its place", "acme", 1, 4, "src/app.js", 7, "acme-1-app-4-f7"},
		{"a long project", "platform.example-of-a-very-long-slug", 1, 4, "src/app.js", 0, "platform.example-of--1-app-4"},
		{"a long name", "acme", 1, 4, "src/" + long + ".js", 0, "acme-1-" + strings.Repeat("a", 55) + "-4"},
		{"everything long", long, 2147483647, 2147483647, long + ".js", 2147483647, strings.Repeat("a", 20) + "-2147483647-" + strings.Repeat("a", 9) + "-2147483647-f2147483647"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := caseID(tc.project, tc.run, tc.file, tc.line, tc.number)
			if got != tc.want || len(got) > 64 {
				t.Errorf("the id is %q of %d characters, want %q", got, len(got), tc.want)
			}
		})
	}
}

// The split is of the id alone, about one in five, and the same for good: these three are what it says today.
func TestTheSplitIsAboutAFifth(t *testing.T) {
	out := 0
	for i := range 10_000 {
		if heldOut(caseID("acme", int32(i/100), fmt.Sprintf("src/file%d.ts", i%100), int32(i), 0)) {
			out++
		}
	}
	if out < 1_850 || out > 2_150 {
		t.Errorf("%d of 10,000 cases are held out, want about 1,990", out)
	}
	for id, want := range map[string]bool{"acme-1-app-3": true, "acme-1-app-4": false, "acme-1-app-13": true} {
		if got := heldOut(id); got != want {
			t.Errorf("%s is held out: %t, want %t", id, got, want)
		}
	}
}

func TestTheNoteSaysHowItWasLabelled(t *testing.T) {
	for want, label := range map[string]labels.Label{
		"true by 1 person; from run 41":                {True: true, People: 1},
		"false by 1 person, blind; from run 41":        {Blind: true, People: 1},
		"true by 2 people, agreed; from run 41":        {True: true, People: 2},
		"true by 2 people, blind, agreed; from run 41": {True: true, Blind: true, People: 2},
		"false by most of 3 people; from run 41":       {Settled: true, People: 3},
		"true by most of 5 people, blind; from run 41": {True: true, Blind: true, Settled: true, People: 5},
	} {
		if got := noteOf(label, 41); got != want {
			t.Errorf("the note of %+v is %q, want %q", label, got, want)
		}
	}
}

func aCase(id, claim string) benchCase {
	return benchCase{
		ID: id, Date: "2026-12-23", Note: "false by 1 person; from run 1", Repo: "https://github.com/example/project",
		Commit: strings.Repeat("2", 40), Change: caseChange{Range: strings.Repeat("1", 40)},
		Finding:     caseFinding{Profile: "security", File: "src/app.js", Line: 4, Category: "command-injection", Claim: claim, Rule: "no-shell"},
		LabelSource: "hand", RefutedBy: []caseSpan{{File: "src/names.js", Start: 3, End: 9}, {File: "a: b.js", Start: 1, End: 1}},
	}
}

// What is sent is YAML and what is checked against quorum's schema is JSON: a reader of the first finds the second, whatever a text
// holds that YAML gives a meaning to. A commit of digits alone, or with one e among them, would be a number.
func TestTheYAMLSaysWhatIsChecked(t *testing.T) {
	texts := []string{
		"plain", `it's "quoted" \ and # no comment`, "- a: b", "yes", "null", "~", "1e10", "0x1F", " led by a space ", "{{ x }}", "%TAG", "@at", "`b`",
		"!!int 3", "a: b", "| fold", "*alias", "&anchor", "2026-12-23", "<<", "<a> & <b>", string(rune(0x1F600)) + string(rune(0x4E2D)), string(rune(0xFFFF)),
	}
	s := benchSuite{Name: "acme-tune", Kind: "panel"}
	for i, text := range texts {
		c := aCase(fmt.Sprintf("acme-1-app-%d", i), text)
		if i%2 == 1 {
			c.Change = caseChange{Paths: []string{"src/" + text}}
			c.Commit, c.Finding.Rule, c.RefutedBy, c.Label = "1234567890123456789012345678901234567e10", "", nil, true
		}
		s.Cases = append(s.Cases, c)
	}

	file, held := s.yaml(heldOutWarning)
	if held != len(texts) {
		t.Fatalf("%d cases were written of %d", held, len(texts))
	}

	var got any
	if err := yaml.UnmarshalWithOptions(file, &got, yaml.Strict()); err != nil {
		t.Fatalf("the file is no YAML: %v\n%s", err, file)
	}
	read, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded(t, read), decoded(t, checked)) {
		t.Errorf("the file reads\n%s\nwant\n%s", read, checked)
	}
	if !bytes.HasPrefix(file, []byte("# "+heldOutWarning+"\n")) {
		t.Errorf("the file begins %.80q, want the words of the held-out cases", file)
	}
	if !bytes.Contains(file, []byte(`claim: "<a> & <b>"`)) {
		t.Error("the file escapes a claim that people read in it too")
	}
}

func decoded(t *testing.T, raw []byte) any {
	t.Helper()
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// quorum reads a suite of at most 1,000 cases and 1 MiB: the cases past either are left out, the oldest labels first, which come last.
func TestTheSuiteStaysWithinQuorumsBounds(t *testing.T) {
	many := benchSuite{Name: "acme-tune", Kind: "panel"}
	for i := range 1_200 {
		many.Cases = append(many.Cases, aCase(fmt.Sprintf("acme-1-app-%d", i), "x"))
	}
	file, held := many.yaml("")
	if held != 1_000 || !bytes.Contains(file, []byte("acme-1-app-999")) || bytes.Contains(file, []byte("acme-1-app-1000")) {
		t.Errorf("%d cases of 1,200 are written, want the first 1,000", held)
	}

	large := benchSuite{Name: "acme-tune", Kind: "panel"}
	for i := range 900 {
		c := aCase(fmt.Sprintf("acme-1-app-%d", i), strings.Repeat("x", 500))
		c.Finding.File = strings.Repeat("d", 2_000)
		large.Cases = append(large.Cases, c)
	}
	file, held = large.yaml("")
	if len(file) > 1<<20 || len(file) < 1<<20-3_500 {
		t.Errorf("the file is of %d bytes, want as near 1 MiB as a case allows", len(file))
	}
	if got := bytes.Count(file, []byte("\n- id: ")); got != held {
		t.Errorf("the file holds %d cases and says %d", got, held)
	}

	// One byte more than the bound leaves a case out, and the bound itself none. No other text of a case is as long as its file may be.
	exact := large.Cases[:held]
	last := &exact[held-1]
	last.Finding.File += strings.Repeat("d", 1<<20-len(file))
	if file, n := (benchSuite{Name: "acme-tune", Kind: "panel", Cases: exact}).yaml(""); len(file) != 1<<20 || n != held {
		t.Errorf("%d cases of %d are written in %d bytes, want each in 1 MiB", n, held, len(file))
	}
	last.Finding.File += "d"
	if _, n := (benchSuite{Name: "acme-tune", Kind: "panel", Cases: exact}).yaml(""); n != held-1 {
		t.Errorf("%d cases of %d are written one byte past 1 MiB, want one less", n, held)
	}
}

func TestAFileSaysWhatItLeavesOut(t *testing.T) {
	of := labelled{project: strings.Repeat("a", 64), leftOut: map[string]int{leftNoLine: 2, leftNotBlind: 3}, cases: map[string][]benchCase{}}
	for i := range 1_005 {
		of.cases[splitTune] = append(of.cases[splitTune], aCase(fmt.Sprintf("acme-1-app-%d", i), "x"))
	}
	var checked benchSuite

	file, err := of.file(splitTune, func(suite []byte) error { return json.Unmarshal(suite, &checked) })

	if err != nil || file.Results != 1_000 || file.LeftOut != 10 {
		t.Errorf("the file holds %d and leaves out %d (%v), want 1,000, and the 5 past them with the 5 that make no case", file.Results, file.LeftOut, err)
	}
	if want := strings.Repeat("a", 55) + "-tune"; checked.Name != want || len(checked.Cases) != 1_000 {
		t.Errorf("what was checked is %s with %d cases, want %s with those of the file", checked.Name, len(checked.Cases), want)
	}
	refusal := errors.New("no suite")
	if _, err := of.file(splitTune, func([]byte) error { return refusal }); !errors.Is(err, refusal) {
		t.Errorf("a suite that quorum's schema refuses is answered %v, want no file", err)
	}
}

func TestARepositoryIsNamedAsQuorumNamesIt(t *testing.T) {
	long := "https://example.com/acme/" + strings.Repeat("a", 175)
	for address, want := range map[string]string{
		"https://github.com/example/project":     "https://github.com/example/project",
		"https://github.com/example/project.git": "https://github.com/example/project",
		"https://GitHub.com/Example/Project":     "https://github.com/Example/Project",
		"https://git-1.example.com/a_b/c.d":      "https://git-1.example.com/a_b/c.d",
		long:                                     long,
		long + "a":                               "",
		"":                                       "",
		"http://github.com/example/project":      "",
		"https://github.com/example":             "",
		"https://github.com/example/.git":        "",
		"https://github.com/example/..":          "",
		"https://github.com/./project":           "",
		"https://github.com/a/b/c":               "",
		"https://github.com:8443/a/b":            "",
		"https://me@github.com/a/b":              "",
		"https://github..com/a/b":                "",
		"https://github.com/a/b?c":               "",
	} {
		if got, ok := repositoryOf(address); got != want || ok != (want != "") {
			t.Errorf("%q is %q, %t, want %q", address, got, ok, want)
		}
	}
}

func TestAPlaceIsAFileOfARepository(t *testing.T) {
	for file, want := range map[string]bool{
		"src/app.js": true, "a": true, ".github/x.yml": true, "a/...": true, strings.Repeat("d", 4096): true, strings.Repeat("d", 4097): false,
		"": false, "/etc/x": false, "a//b": false, "a/": false, "./a": false, "a/./b": false, "../a": false, "a/..": false,
		"a" + string(rune(0x200B)): false,
	} {
		if isPlace(file) != want {
			t.Errorf("%.40q is a place: %t, want %t", file, !want, want)
		}
	}
}

// A judgement holds on each of two findings that were merged into one, so two can name places: the last is what people say now.
func TestTheLastJudgementRefutes(t *testing.T) {
	commit := strings.Repeat("2", 40)
	judged := func(places ...string) db.LabelledClaimsRow {
		raw, err := json.Marshal(places)
		if err != nil {
			t.Fatal(err)
		}
		return db.LabelledClaimsRow{SourceKind: "paths", SourceCommit: commit, RefutedBy: raw}
	}
	var many []string
	for i := range 20 {
		many = append(many, fmt.Sprintf("src/a.js:%d-%d", i+1, i+1000))
	}

	got, err := refutedBy([]db.LabelledClaimsRow{judged("src/old.js:1-2"), judged(many...), judged()}, commit)

	if err != nil || len(got) != 16 || got[0] != (caseSpan{File: "src/a.js", Start: 1, End: 500}) {
		t.Errorf("the case is refuted by %v (%v), want the first 16 places of the last judgement that names some, 500 lines each", got, err)
	}
}
