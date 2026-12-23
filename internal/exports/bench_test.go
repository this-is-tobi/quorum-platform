package exports_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/goccy/go-yaml"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// The two files of a project's cases. The fixture's findings are on line 42, so that the first run's of a, d, e, f and h are to tune
// with, and those of b, c and g held out: the split is of the id alone, `alpha-1-a-42`.
const (
	tune    = "tune"
	heldOut = "held-out"
	// base is the commit the fixture's review began at.
	base       = "1111111111111111111111111111111111111111"
	repository = "https://github.com/example/project"
)

type suite struct {
	Name, Kind string
	Cases      []struct {
		ID, Date, Note, Repo, Commit string
		Change                       struct {
			Range string
			Paths []string
		}
		Finding struct {
			Profile, File, Category, Claim, Rule string
			Line                                 int
		}
		Label       bool
		LabelSource string `yaml:"labelSource"`
		RefutedBy   []struct {
			File       string
			Start, End int
		} `yaml:"refutedBy"`
	}
}

// ids are those of the cases, in the order of the file.
func (s suite) ids() string {
	var ids []string
	for _, c := range s.Cases {
		ids = append(ids, c.ID)
	}
	return strings.Join(ids, " ")
}

// newBench is an env whose project has a repository, and a second person who triages it.
func newBench(t *testing.T) (*env, *http.Cookie) {
	t.Helper()
	e := newEnv(t)
	e.AsOwner(func(o platformtest.Owner) { o.Exec("update projects set repository = $1", repository) })
	bob, _ := e.SignIn("bob", authz.Triager)
	return e, bob
}

func (e *env) getCases(cookie *http.Cookie, split string) *httptest.ResponseRecorder {
	return e.Do(http.MethodGet, "/v1/projects/alpha/exports/bench-cases?split="+split, cookie, "")
}

// cases is a file of the cases, held to quorum's schema and to the rules its code adds, with its bytes.
func (e *env) cases(split string) (suite, []byte) {
	e.T.Helper()
	t := e.T.(*testing.T)
	rec := e.getCases(e.tia, split)
	if rec.Code != http.StatusOK {
		t.Fatalf("the %s cases answered %d %q, want 200", split, rec.Code, rec.Body)
	}
	content := rec.Body.Bytes()
	var doc any
	if err := yaml.UnmarshalWithOptions(content, &doc, yaml.Strict()); err != nil {
		t.Fatalf("the file is no YAML: %v\n%s", err, content)
	}
	held, err := contracts.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := held.CheckSuite([]byte(marshal(t, doc))); err != nil {
		t.Fatalf("the file is no suite of quorum's: %v\n%s", err, content)
	}
	var out suite
	if err := yaml.Unmarshal(content, &out); err != nil {
		t.Fatal(err)
	}
	followsQuorum(t, out)
	return out, content
}

var repositoryShape = regexp.MustCompile(`^https://[a-z0-9-]+(\.[a-z0-9-]+)*/[\w.-]+/[\w.-]+$`)

// followsQuorum holds a suite to what quorum's code asks of one and its schema cannot say.
func followsQuorum(t *testing.T, s suite) {
	t.Helper()
	seen := map[string]bool{}
	for _, c := range s.Cases {
		if seen[c.ID] {
			t.Errorf("two cases are %s", c.ID)
		}
		seen[c.ID] = true
		if !repositoryShape.MatchString(c.Repo) || strings.HasSuffix(c.Repo, ".git") {
			t.Errorf("%s is of the repository %q", c.ID, c.Repo)
		}
		if (c.Change.Range == "") == (len(c.Change.Paths) == 0) || c.Change.Range == c.Commit {
			t.Errorf("%s reads %+v at %s, want a range of another commit or paths", c.ID, c.Change, c.Commit)
		}
		if _, err := time.Parse(time.DateOnly, c.Date); err != nil {
			t.Errorf("%s is of the day %q", c.ID, c.Date)
		}
		for what, text := range map[string]string{"note": c.Note, "claim": c.Finding.Claim, "category": c.Finding.Category, "file": c.Finding.File} {
			if strings.IndexFunc(text, func(r rune) bool { return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) }) >= 0 {
				t.Errorf("the %s of %s holds a hidden character: %q", what, c.ID, text)
			}
		}
		if n := len(utf16.Encode([]rune(c.Finding.Claim))); n > 500 {
			t.Errorf("the claim of %s is of %d units, over 500", c.ID, n)
		}
		if c.Label && len(c.RefutedBy) > 0 || c.LabelSource != "hand" {
			t.Errorf("%s is labelled %t by %q and refuted by %v", c.ID, c.Label, c.LabelSource, c.RefutedBy)
		}
		for _, span := range c.RefutedBy {
			if span.Start > span.End || span.End-span.Start >= 500 {
				t.Errorf("%s is refuted by %+v, want at most 500 lines", c.ID, span)
			}
		}
	}
}

type summary struct {
	SARIF struct {
		Results, Dismissed int
		LeftOut            map[string]int
	}
	BenchCases struct {
		Tune, HeldOut struct{ Cases, True, False int }
		LeftOut       map[string]int
	}
	Agreement   json.RawMessage
	PublicViews struct{ Runs, Of int }
}

func (e *env) summary() summary {
	e.T.Helper()
	rec := e.Do(http.MethodGet, "/v1/projects/alpha/exports", e.tia, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the summary answered %d %q, want 200", rec.Code, rec.Body)
	}
	var out summary
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.T.Fatal(err)
	}
	return out
}

// says is a person's answer about the claim the last run made of the finding of a letter.
func (e *env) says(cookie *http.Cookie, letter, stage, answer string) {
	e.T.Helper()
	var occurrence string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&occurrence}, `select o.id::text from occurrences o join runs r on r.id = o.run_id join findings f on f.id = o.finding_id
			where f.file like '%/' || $1 || '.%' order by r.number desc limit 1`, letter)
	})
	body := fmt.Sprintf(`{"occurrence":%q,"stage":%q,"answer":%q}`, occurrence, stage, answer)
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/audit-answers", cookie, body); rec.Code != http.StatusCreated {
		e.T.Fatalf("the answer was answered %d %q, want 201", rec.Code, rec.Body)
	}
}

func (e *env) blind(cookie *http.Cookie, letter, answer string) {
	e.T.Helper()
	e.says(cookie, letter, "blind", answer)
}

// readAt dates what the platform's clock and the database's say of the runs, which a test holds apart: each run was read that many
// hours after the test's day began.
func (e *env) readAt(hours ...int) {
	e.T.Helper()
	e.AsOwner(func(o platformtest.Owner) {
		for i, h := range hours {
			o.Exec("update runs set read_at = $1, received_at = $1 where number = $2", today.Add(time.Duration(h)*time.Hour), i+1)
		}
	})
}

// ofPaths is the edit of a result whose review read files at a commit.
func ofPaths(commit string, paths ...string) func(doc map[string]any) {
	return func(doc map[string]any) {
		doc["meta"].(map[string]any)["source"] = map[string]any{"kind": "paths", "commit": commit, "paths": paths, "skips": false, "objectFormat": "sha1"}
	}
}

// ofWorkingTree is the edit of a result whose review read changes that are in no commit: it names the one they were made upon.
func ofWorkingTree(doc map[string]any) {
	doc["meta"].(map[string]any)["source"] = map[string]any{"kind": "local", "head": head, "objectFormat": "sha1"}
}

func TestACaseIsMadeOfItsFinding(t *testing.T) {
	e, bob := newBench(t)
	e.send(e.result(nil, at("a", "high"), in("d", discarded)))
	e.send(e.result(ofPaths(strings.Repeat("4", 40), "src/h.ts", "src/other.ts"), at("h", "high").with(func(v map[string]any) { v["rule"] = "no-early-return" })))
	e.readAt(-24, -1)
	e.blind(e.tia, "a", "true")
	e.blind(bob, "a", "true")
	e.clock.Advance(time.Minute)
	e.decide("d", `{"axis":"judgement","value":"false","reason":"checked-elsewhere","locations":["src/caller.ts:10-24","src/a:b.ts:1-900"]}`)

	rec := e.getCases(e.tia, tune)

	if got := rec.Header().Get("Content-Type"); got != "application/yaml" {
		t.Errorf("the file is sent as %q, want application/yaml", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="alpha-tune.yaml"` {
		t.Errorf("the file is sent with %q, want an attachment named alpha-tune.yaml", got)
	}
	want := `name: "alpha-tune"
kind: "panel"
cases:
- id: "alpha-1-d-42"
  date: "2026-12-22"
  note: "false by 1 person; from run 1"
  repo: "` + repository + `"
  commit: "` + head + `"
  change:
    range: "` + base + `"
  finding:
    profile: "code-review"
    file: "src/d.ts"
    line: 42
    category: "logic-error"
    claim: "The claim about d."
  label: false
  labelSource: "hand"
  refutedBy:
  - file: "src/caller.ts"
    start: 10
    end: 24
  - file: "src/a:b.ts"
    start: 1
    end: 500
- id: "alpha-1-a-42"
  date: "2026-12-22"
  note: "true by 2 people, blind, agreed; from run 1"
  repo: "` + repository + `"
  commit: "` + head + `"
  change:
    range: "` + base + `"
  finding:
    profile: "code-review"
    file: "src/a.ts"
    line: 42
    category: "logic-error"
    claim: "The claim about a."
  label: true
  labelSource: "hand"
`
	if got := rec.Body.String(); got != want {
		t.Errorf("the file is\n%s\nwant\n%s", got, want)
	}

	e.clock.Advance(time.Minute)
	e.blind(e.tia, "h", "false")
	got, _ := e.cases(tune)
	if len(got.Cases) != 3 {
		t.Fatalf("the cases are %s, want three", got.ids())
	}
	c := got.Cases[0]
	if c.ID != "alpha-2-h-42" || c.Commit != strings.Repeat("4", 40) || !slices.Equal(c.Change.Paths, []string{"src/h.ts"}) || c.Finding.Rule != "no-early-return" || len(c.RefutedBy) != 0 {
		t.Errorf("the case of a review of paths is %+v, want the cited file alone at the commit it was read at", c)
	}
	if n := len(e.summary().BenchCases.LeftOut); n != 0 {
		t.Errorf("the summary says that it leaves out %v, want nothing", e.summary().BenchCases.LeftOut)
	}
}

// What a case asks of the panel is fixed when the first person speaks: a later run, a judgement and its end change none of it.
func TestACaseNeverChangesWithALaterRun(t *testing.T) {
	e, bob := newBench(t)
	e.upload(at("a", "high"), at("d", "high"))
	e.readAt(-1)
	e.blind(e.tia, "a", "true")
	e.decide("d", `{"axis":"judgement","value":"false","reason":"wrong-claim"}`)
	asked := func() string {
		got, _ := e.cases(tune)
		var out []string
		for _, c := range got.Cases {
			out = append(out, fmt.Sprintf("%s %s %+v %+v", c.ID, c.Commit, c.Change, c.Finding))
		}
		slices.Sort(out)
		return strings.Join(out, "\n")
	}
	first := asked()

	moved := func(v map[string]any) { v["line"], v["summary"] = 57, "Another claim." }
	e.clock.Advance(3 * time.Hour)
	e.send(e.result(ofPaths(strings.Repeat("4", 40), "src/a.ts"), at("a", "high").with(moved), at("d", "high").with(moved)))
	e.readAt(-1, 2)
	e.blind(bob, "a", "true")
	e.decide("d", `{"axis":"judgement","value":"true","follows":"`+e.decisionOf("d")+`"}`)

	if got := asked(); got != first {
		t.Errorf("after another run the cases ask\n%s\nwant what they asked before\n%s", got, first)
	}
	if got, _ := e.cases(tune); got.Cases[0].Label != true || got.Cases[1].Label != true {
		t.Errorf("the labels are %+v, want both true: d was judged again", got.Cases)
	}
}

func (e *env) decisionOf(letter string) string {
	e.T.Helper()
	var id string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&id}, `select d.id::text from decisions d join findings f on f.id = d.finding_id
			where f.file = $1 and not exists (select 1 from decisions s where s.supersedes = d.id)`, "src/"+letter+".ts")
	})
	return id
}

// A judgement names no claim: it is of the last one that was read when the person made it.
func TestAJudgementIsOfTheClaimItWasMadeUpon(t *testing.T) {
	e, _ := newBench(t)
	claim := func(words string) func(v map[string]any) { return func(v map[string]any) { v["summary"] = words } }
	e.upload(at("a", "high").with(claim("The first.")))
	e.upload(at("a", "high").with(claim("The second.")))
	e.upload(at("a", "high").with(claim("The third.")))
	e.readAt(-2, -1, 1)
	e.decide("a", `{"axis":"judgement","value":"true"}`)

	if got, _ := e.cases(tune); len(got.Cases) != 1 || got.Cases[0].Finding.Claim != "The second." || got.Cases[0].ID != "alpha-2-a-42" {
		t.Errorf("the case is %+v, want one of the second run's claim", got.Cases)
	}

	// A judgement the platform's clock dates before every run that found the finding is of the first of them.
	e.upload(at("f", "high").with(claim("The fourth.")))
	e.upload(at("f", "high").with(claim("The fifth.")))
	e.decide("f", `{"axis":"judgement","value":"true"}`)
	e.readAt(-2, -1, 1, 1, 2)
	if got, _ := e.cases(tune); !strings.Contains(got.ids(), "alpha-4-f-42") {
		t.Errorf("the cases are %s, want one of the fourth run's claim", got.ids())
	}
}

// Whoever says that a flaw cannot be exploited says nothing of its claim, so the first who does is somebody else.
func TestAClaimIsNotSpokenOfByWhoSaysItIsNotExploitable(t *testing.T) {
	e, bob := newBench(t)
	e.upload(at("a", "high"))
	e.readAt(-1)
	e.decide("a", `{"axis":"judgement","value":"not-exploitable","reason":"not-in-execute-path"}`)
	e.clock.Advance(2 * time.Hour)
	e.upload(at("a", "high"))
	e.readAt(-1, 1)
	e.blind(bob, "a", "true")

	if got, _ := e.cases(tune); got.ids() != "alpha-2-a-42" {
		t.Errorf("the cases are %s, want the claim of the second run", got.ids())
	}
}

// What was said of a finding merged into another counts for that one, by the claim it was said of.
func TestWhatWasSaidOfAnAliasMakesTheCase(t *testing.T) {
	e, _ := newBench(t)
	e.upload(at("a", "high"), at("d", "high"), at("f", "high"), at("i", "high"))
	e.readAt(-1)
	e.blind(e.tia, "d", "true")
	e.decide("f", `{"axis":"judgement","value":"true"}`)
	e.merge("d", "a")
	e.merge("f", "i")

	if got, _ := e.cases(tune); got.ids() != "alpha-1-f-42 alpha-1-d-42" {
		t.Errorf("the cases are %s, want those of the two claims people spoke of", got.ids())
	}
}

// When most people say that a claim is true, the places by which one of them refuted it are none of the case's: quorum refuses a suite
// with a true case that is refuted.
func TestATrueCaseIsRefutedByNothing(t *testing.T) {
	e, bob := newBench(t)
	ann, _ := e.SignIn("ann", authz.Triager)
	e.upload(at("a", "high"))
	e.readAt(-1)
	e.decide("a", `{"axis":"judgement","value":"false","reason":"checked-elsewhere","locations":["src/caller.ts:3-4"]}`)
	e.blind(bob, "a", "true")
	e.blind(ann, "a", "true")

	got, _ := e.cases(tune)
	if len(got.Cases) != 1 || !got.Cases[0].Label || len(got.Cases[0].RefutedBy) != 0 {
		t.Errorf("the cases are %+v, want one that is true and that nothing refutes", got.Cases)
	}
}

// Two findings of one run that come to one id keep the one each was given, whichever is labelled first.
func TestTwoFindingsOfOnePlaceKeepTheirIDs(t *testing.T) {
	e, _ := newBench(t)
	place := func(file string) func(v map[string]any) { return func(v map[string]any) { v["file"] = file } }
	e.upload(at("a", "high").with(place("one/a.ts")), at("d", "high").with(place("two/A.js")), at("e", "high").with(place("three/a.go")))
	e.readAt(-1)
	of := func() map[string]string {
		files := map[string]string{}
		for _, split := range []string{tune, heldOut} {
			if rec := e.getCases(e.tia, split); rec.Code == http.StatusOK {
				got, _ := e.cases(split)
				for _, c := range got.Cases {
					files[c.Finding.File] = c.ID
				}
			}
		}
		return files
	}

	e.blindOf(e.tia, "three/a.go", "true")
	if got, want := of(), map[string]string{"three/a.go": "alpha-1-a-42-f3"}; !maps.Equal(got, want) {
		t.Errorf("alone the highest of the three is %v, want %v", got, want)
	}
	e.blindOf(e.tia, "one/a.ts", "true")
	e.blindOf(e.tia, "two/A.js", "true")
	if got, want := of(), map[string]string{"one/a.ts": "alpha-1-a-42", "two/A.js": "alpha-1-a-42-f2", "three/a.go": "alpha-1-a-42-f3"}; !maps.Equal(got, want) {
		t.Errorf("the three are %v, want %v", got, want)
	}
}

func (e *env) blindOf(cookie *http.Cookie, file, answer string) {
	e.T.Helper()
	var occurrence string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&occurrence}, "select o.id::text from occurrences o join findings f on f.id = o.finding_id where f.file = $1", file)
	})
	body := fmt.Sprintf(`{"occurrence":%q,"stage":"blind","answer":%q}`, occurrence, answer)
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/audit-answers", cookie, body); rec.Code != http.StatusCreated {
		e.T.Fatalf("the answer was answered %d %q, want 201", rec.Code, rec.Body)
	}
}

// What tests the panel is labelled blind or is in neither file: in the other it would tune what it should test.
func TestOnlyBlindLabelsAreHeldOut(t *testing.T) {
	e, bob := newBench(t)
	e.upload(at("a", "high"), at("b", "high"), at("c", "high"))
	e.readAt(-1)
	e.decide("a", `{"axis":"judgement","value":"true"}`)
	e.decide("b", `{"axis":"judgement","value":"true"}`)
	e.blind(e.tia, "c", "false")

	got, _ := e.cases(tune)
	if got.ids() != "alpha-1-a-42" || got.Name != "alpha-tune" {
		t.Errorf("%s holds %q, want a alone", got.Name, got.ids())
	}
	got, content := e.cases(heldOut)
	if got.ids() != "alpha-1-c-42" || got.Name != "alpha-held-out" {
		t.Errorf("%s holds %q, want c alone", got.Name, got.ids())
	}
	if !strings.HasPrefix(string(content), "# Never tune a prompt or a guideline with these cases: they test what the others tuned.\n") {
		t.Errorf("the file begins %.90q", content)
	}
	if left := e.summary().BenchCases.LeftOut; !maps.Equal(left, map[string]int{"not-blind": 1}) {
		t.Errorf("the summary leaves out %v, want b, whose id is held out and whose label is not blind", left)
	}

	e.blind(bob, "b", "true")
	if got, _ := e.cases(heldOut); got.ids() != "alpha-1-c-42 alpha-1-b-42" {
		t.Errorf("once somebody labelled b blind the held-out cases are %s, want b after c: both were spoken of at one time, and c is the newer", got.ids())
	}
	for _, id := range []string{"alpha-1-a-42", "alpha-1-b-42", "alpha-1-c-42"} {
		sum := sha256.Sum256([]byte(id))
		if got, _ := e.cases(heldOut); strings.Contains(got.ids(), id) != (sum[0] < 51) {
			t.Errorf("%s is in the held-out file against the first byte of its hash, %d", id, sum[0])
		}
	}
}

func TestWhatMakesNoCaseIsCounted(t *testing.T) {
	e, bob := newBench(t)
	set := func(key string, value any) func(v map[string]any) { return func(v map[string]any) { v[key] = value } }
	e.upload(
		at("a", "high"),
		at("d", "high"),
		at("e", "high"),
		at("f", "high").with(set("line", 0)),
		at("h", "high").with(set("file", "../h.ts")),
		at("i", "high").with(set("summary", "")),
		at("k", "high").with(set("file", "src/k"+string(rune(0x202E))+".ts")),
		at("l", "high").with(set("category", "")),
		at("n", "high"),
	)
	e.send(e.result(ofWorkingTree, at("p", "high")))
	e.send(e.result(func(doc map[string]any) {
		source := doc["meta"].(map[string]any)["source"].(map[string]any)
		source["base"] = source["head"]
	}, at("q", "high")))
	e.readAt(-1, -1, -1)
	e.blind(e.tia, "a", "true")
	e.blind(e.tia, "d", "true")
	e.blind(bob, "d", "false")
	e.blind(e.tia, "e", "unsure")
	for _, file := range []string{"src/f.ts", "../h.ts", "src/i.ts", "src/k" + string(rune(0x202E)) + ".ts", "src/l.ts", "src/p.ts", "src/q.ts"} {
		e.blindOf(e.tia, file, "true")
	}

	if got, _ := e.cases(tune); got.ids() != "alpha-1-a-42" {
		t.Errorf("the cases are %s, want a alone", got.ids())
	}
	want := map[string]int{"disagreement": 1, "no-label": 1, "no-line": 1, "no-path": 2, "no-text": 2, "no-commit": 2}
	if left := e.summary().BenchCases.LeftOut; !maps.Equal(left, want) {
		t.Errorf("the summary leaves out %v, want %v: n, of which nobody said anything, is not counted", left, want)
	}
}

// The claim that makes no case gives way to the next that somebody spoke of.
func TestTheFirstClaimThatMakesACaseIsTaken(t *testing.T) {
	e, bob := newBench(t)
	e.send(e.result(ofWorkingTree, at("a", "high")))
	e.readAt(-1)
	e.blind(e.tia, "a", "true")
	e.clock.Advance(time.Hour)
	e.upload(at("a", "high"))
	e.readAt(-1, 0)
	e.blind(bob, "a", "true")

	if got, _ := e.cases(tune); got.ids() != "alpha-2-a-42" || got.Cases[0].Note != "true by 2 people, blind, agreed; from run 2" {
		t.Errorf("the case is %+v, want one of the second run, which names a commit", got.Cases)
	}
}

func TestTheFirstClaimSaysWhyNoneMakesACase(t *testing.T) {
	e, bob := newBench(t)
	e.send(e.result(ofWorkingTree, at("a", "high")))
	e.readAt(-1)
	e.blind(e.tia, "a", "true")
	e.clock.Advance(time.Hour)
	e.upload(at("a", "high").with(func(v map[string]any) { v["line"] = 0 }))
	e.readAt(-1, 0)
	e.blind(bob, "a", "true")

	if left := e.summary().BenchCases.LeftOut; !maps.Equal(left, map[string]int{"no-commit": 1}) {
		t.Errorf("the summary leaves out %v, want the one for what its first claim lacks", left)
	}
}

func TestTheClaimIsTheOneThePanelRead(t *testing.T) {
	e, _ := newBench(t)
	written := "ask @octocat about #12: https://example.com/x" + string(rune(0x202E)) + " ::error::y ##[z]"
	e.upload(at("a", "high").with(func(v map[string]any) { v["summary"] = written }))
	e.readAt(-1)
	e.blind(e.tia, "a", "true")

	got, _ := e.cases(tune)

	if want := "ask @octocat about #12: https://example.com/x<U+202E> ::error::y ##[z]"; got.Cases[0].Finding.Claim != want {
		t.Errorf("the claim is %q, want %q: a hidden character is shown and nothing else is changed", got.Cases[0].Finding.Claim, want)
	}
}

// The places that refute a finding are lines as the person read them, at the head of a range. quorum reads them at the commit the range
// began from, and refuses a suite that names a line past the end of a file there: so a file the change touched is none.
func TestAPlaceTheChangeTouchedRefutesNoCaseOfARange(t *testing.T) {
	e, _ := newBench(t)
	judged := `{"axis":"judgement","value":"false","reason":"checked-elsewhere","locations":["src/handler.ts:10-24","src/made.ts:1-2","src/caller.ts:3-4"]}`
	leftOut := func(file string) func(map[string]any) {
		return func(doc map[string]any) {
			doc["meta"].(map[string]any)["leftOut"] = []any{map[string]any{"file": file, "reason": "excluded"}}
		}
	}
	e.send(e.result(leftOut("src/made.ts"), at("a", "high")))
	e.send(e.result(ofPaths(strings.Repeat("4", 40), "src/d.ts"), at("d", "high")))
	e.send(e.result(func(doc map[string]any) {
		leftOut("")(doc)
		profile := doc["meta"].(map[string]any)["profiles"].(map[string]any)["code-review"].(map[string]any)
		profile["coverage"] = append(profile["coverage"].([]any), map[string]any{"file": "src/caller.ts", "status": "reviewed"})
	}, at("f", "high")))
	e.readAt(-1, -1, -1)
	for _, letter := range []string{"a", "d", "f"} {
		e.decide(letter, judged)
	}

	refuted := map[string]string{}
	got, _ := e.cases(tune)
	for _, c := range got.Cases {
		refuted[c.Finding.File] = fmt.Sprintf("%v", c.RefutedBy)
	}
	want := map[string]string{
		"src/a.ts": "[{src/caller.ts 3 4}]",
		"src/d.ts": "[{src/handler.ts 10 24} {src/made.ts 1 2} {src/caller.ts 3 4}]",
		"src/f.ts": "[]",
	}
	if !maps.Equal(refuted, want) {
		t.Errorf("the cases are refuted by %v, want %v: a's change touched one file it reviewed and one it left out, and not the third, which f's did, d's files are read at its own commit, and a part of f's change names no file", refuted, want)
	}
}

// The places are of the code the person read, so they are the case's when that is what it reads too.
func TestARefutationIsOfTheCommitOfItsCase(t *testing.T) {
	e, _ := newBench(t)
	judged := `{"axis":"judgement","value":"false","reason":"checked-elsewhere","locations":["src/caller.ts:10-24","../out.ts:1-2"]%s}`
	e.upload(at("a", "high"), at("d", "high"), at("e", "high"))
	e.readAt(-1)
	e.blind(e.tia, "a", "false")
	e.blind(e.tia, "d", "false")
	e.decide("d", fmt.Sprintf(judged, ""))
	e.decide("e", `{"axis":"judgement","value":"false","reason":"checked-elsewhere","locations":["/etc/x:1-2"]}`)
	e.clock.Advance(2 * time.Hour)
	e.send(e.result(ofPaths(strings.Repeat("4", 40), "src/a.ts"), at("a", "high"), at("d", "high")))
	e.readAt(-1, 1)
	e.decide("a", fmt.Sprintf(judged, ""))

	refuted := map[string]string{}
	got, _ := e.cases(tune)
	for _, c := range got.Cases {
		refuted[c.ID] = fmt.Sprintf("%v", c.RefutedBy)
	}
	want := map[string]string{"alpha-1-a-42": "[]", "alpha-1-d-42": "[{src/caller.ts 10 24}]", "alpha-1-e-42": "[]"}
	if !maps.Equal(refuted, want) {
		t.Errorf("the cases are refuted by %v, want %v: a was judged at another commit, and a place out of the repository is none", refuted, want)
	}

	// A judgement that no longer holds refutes nothing.
	e.decide("d", `{"axis":"judgement","value":"false","reason":"wrong-claim","follows":"`+e.decisionOf("d")+`"}`)
	if got, content := e.cases(tune); strings.Contains(string(content), "refutedBy") {
		t.Errorf("a judgement that was changed refutes %s still", got.ids())
	}
}

func TestTheSummaryCountsWhatTheFilesHold(t *testing.T) {
	e, bob := newBench(t)
	empty := e.summary()
	if empty.SARIF.Results != 0 || empty.BenchCases.Tune.Cases != 0 || empty.SARIF.LeftOut == nil || empty.BenchCases.LeftOut == nil {
		t.Errorf("a project with no run says %+v, want nothing to export", empty)
	}
	e.upload(at("a", "high"), at("b", "high"), at("c", "medium"), at("d", "low"), in("e", discarded), in("f", unreviewed),
		at("h", "high").with(func(v map[string]any) { v["file"] = "../h.ts" }))
	e.send(marshal(t, fixture(t, "public-view.json")))
	e.readAt(-1, -1)
	e.blind(e.tia, "b", "true")
	e.blind(e.tia, "c", "false")
	e.blind(bob, "c", "false")
	e.blind(e.tia, "e", "true")
	e.decide("a", `{"axis":"judgement","value":"true"}`)
	e.decide("d", `{"axis":"judgement","value":"false","reason":"wrong-claim"}`)
	e.decide("f", `{"axis":"suppression","value":"suppressed"}`)

	got := e.summary()

	open, _ := e.export("")
	all, _ := e.export("?suppressed=true")
	if n := len(open.Runs[0].Results); got.SARIF.Results != n || got.SARIF.Dismissed != len(all.Runs[0].Results)-n || got.SARIF.Dismissed != 2 {
		t.Errorf("the summary says %+v of SARIF, want the %d results of the file and the %d more with those set aside", got.SARIF, n, len(all.Runs[0].Results)-n)
	}
	if !maps.Equal(got.SARIF.LeftOut, map[string]int{"no-path": 1}) {
		t.Errorf("the summary says that SARIF leaves out %v, want the one whose file is no place", got.SARIF.LeftOut)
	}
	for split, said := range map[string]struct{ Cases, True, False int }{tune: got.BenchCases.Tune, heldOut: got.BenchCases.HeldOut} {
		file, _ := e.cases(split)
		var held struct{ Cases, True, False int }
		for _, c := range file.Cases {
			held.Cases++
			if c.Label {
				held.True++
			} else {
				held.False++
			}
		}
		if said != held || held.Cases == 0 {
			t.Errorf("the summary says %+v of the %s cases, the file holds %+v", said, split, held)
		}
	}
	if got.PublicViews.Runs != 1 || got.PublicViews.Of != 2 {
		t.Errorf("the summary says %+v of the public views, want 1 of 2", got.PublicViews)
	}
	if rec := e.Do(http.MethodGet, "/v1/projects/alpha/labels", e.tia, ""); strings.TrimSpace(rec.Body.String()) != string(got.Agreement) {
		t.Errorf("the summary's agreement is %s, want what get-labels says: %s", got.Agreement, rec.Body)
	}
}

func TestCasesAreRefused(t *testing.T) {
	e, _ := newBench(t)
	e.upload(at("a", "high"))
	e.readAt(-1)
	refused := func(split string, status int, code, title string) {
		t.Helper()
		rec := e.getCases(e.tia, split)
		if body := platformtest.ProblemOf(t, rec); rec.Code != status || body["code"] != code || title != "" && body["title"] != title {
			t.Errorf("the %s cases answered %d %v, want %d %s", split, rec.Code, body, status, code)
		}
	}

	refused(tune, http.StatusConflict, "export.no-case", "No labelled finding makes a case of this file yet.")
	e.blind(e.tia, "a", "true")
	refused(heldOut, http.StatusConflict, "export.no-case", "No labelled finding makes a case of this file yet.")
	refused("everything", http.StatusUnprocessableEntity, "request.invalid", "")
	for _, address := range []string{"", "https://github..com/example/project", "https://github.com/example/..", "http://github.com/example/project"} {
		e.AsOwner(func(o platformtest.Owner) { o.Exec("update projects set repository = $1", address) })
		refused(tune, http.StatusConflict, "export.no-repository", "Bench cases need the project's repository as https://<host>/<owner>/<name>: set it in Settings.")
	}
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update projects set repository = 'https://GitHub.com/Example/Project'")
	})
	if got, _ := e.cases(tune); got.Cases[0].Repo != "https://github.com/Example/Project" {
		t.Errorf("the case is of %s, want the host in lower case, as quorum wants it", got.Cases[0].Repo)
	}
	if n := e.count("select count(*) from audit_entries where action = 'export.made'"); n != 1 {
		t.Errorf("the trail holds %d exports, want the one that was made", n)
	}
	if rec := e.getCases(e.vic, tune); rec.Code != http.StatusForbidden {
		t.Errorf("a viewer's export answered %d, want 403", rec.Code)
	}
}

func TestTheCasesAreRecorded(t *testing.T) {
	e, _ := newBench(t)
	e.upload(at("a", "high"), at("c", "high"), at("d", "high"))
	e.readAt(-1)
	e.blind(e.tia, "a", "true")
	e.blind(e.tia, "c", "true")
	e.blind(e.tia, "d", "unsure")

	for _, split := range []string{tune, heldOut} {
		_, content := e.cases(split)
		var detail string
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&detail}, "select detail::text from audit_entries where action = 'export.made' order by seq desc limit 1")
		})
		if want := fmt.Sprintf(`{"split": %q, "format": "bench-cases", "sha256": %q, "leftOut": 1, "results": 1}`, split, sha256Of(content)); detail != want {
			t.Errorf("the entry says %s, want %s", detail, want)
		}
	}
}

// Another project's words and findings are in no file of this one, and an alias is no case of its own.
func TestTheCasesAreOfTheProjectAlone(t *testing.T) {
	e, bob := newBench(t)
	e.upload(at("a", "high"), at("d", "high"))
	e.AddProject("beta")
	e.AsOwner(func(o platformtest.Owner) { o.Exec("update projects set repository = $1", repository) })
	e.readAt(-1)
	e.blind(e.tia, "a", "true")
	e.blind(bob, "d", "true")
	e.merge("d", "a")

	got, _ := e.cases(tune)
	if len(got.Cases) != 1 || got.Cases[0].Note != "true by 2 people, blind, agreed; from run 1" {
		t.Errorf("the cases are %+v, want one of the two findings that are one", got.Cases)
	}
	if rec := e.Do(http.MethodGet, "/v1/projects/beta/exports/bench-cases?split=tune", e.tia, ""); rec.Code != http.StatusConflict {
		t.Errorf("the cases of a project with no label answered %d %q, want 409", rec.Code, rec.Body)
	}
}
