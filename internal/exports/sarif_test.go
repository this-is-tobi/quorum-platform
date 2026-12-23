package exports_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// log is a SARIF file, as far as the tests read it.
type log struct {
	Runs []struct {
		Tool struct {
			Driver struct {
				Name            string
				SemanticVersion string
				Rules           []struct {
					ID   string
					Help struct{ Text string }
				}
			}
		}
		Results    []result
		Properties struct {
			Commit      string
			LeftOut     map[string]int
			PublicViews string
		}
	}
}

type result struct {
	RuleID    string
	RuleIndex int
	Level     string
	Message   struct{ Text string }
	Locations []struct {
		PhysicalLocation struct {
			ArtifactLocation struct{ URI string }
			Region           struct{ StartLine, StartColumn, EndLine, EndColumn int }
		}
	}
	PartialFingerprints map[string]string
	BaselineState       string
	Suppressions        []struct{ Kind, Status, Justification string }
	Properties          struct {
		Finding   int
		List      string
		Votes     []map[string]any
		Judgement string
	}
}

func (r result) uri() string { return r.Locations[0].PhysicalLocation.ArtifactLocation.URI }

// schema is OASIS's, whose formats are held as well.
var schema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	raw, err := os.ReadFile(filepath.Join("testdata", "sarif-2.1.0.schema.json"))
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	const at = "https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json"
	if err := compiler.AddResource(at, doc); err != nil {
		return nil, err
	}
	return compiler.Compile(at)
})

// valid holds a file to the schema.
func valid(t *testing.T, content []byte) {
	t.Helper()
	compiled, err := schema()
	if err != nil {
		t.Fatalf("the schema does not compile: %v", err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("the file is no JSON: %v", err)
	}
	if err := compiled.Validate(doc); err != nil {
		t.Fatalf("the file is no SARIF 2.1.0: %v\n%.2000s", err, content)
	}
}

// export is the file a triager gets, held to the schema, with its bytes.
func (e *env) export(query string) (log, []byte) {
	e.T.Helper()
	rec := e.get(e.tia, query)
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the export answered %d %q, want 200", rec.Code, rec.Body)
	}
	valid(e.T.(*testing.T), rec.Body.Bytes())
	var out log
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.T.Fatal(err)
	}
	return out, rec.Body.Bytes()
}

// files are the letters of the files the results are in, in the order of the results.
func (l log) files() string {
	var letters []string
	for _, r := range l.Runs[0].Results {
		letters = append(letters, strings.TrimSuffix(strings.TrimPrefix(r.uri(), "src/"), ".ts"))
	}
	return strings.Join(letters, " ")
}

func (l log) of(t *testing.T, letter string) result {
	t.Helper()
	for _, r := range l.Runs[0].Results {
		if r.uri() == "src/"+letter+".ts" {
			return r
		}
	}
	t.Fatalf("the file holds no result of %s: it holds %s", letter, l.files())
	return result{}
}

func TestTheSARIFOfAProject(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"), in("b", unreviewed), in("c", discarded))
	e.fromCI(1, "main", "push")

	rec := e.get(e.tia, "")

	if got := rec.Header().Get("Content-Type"); got != "application/sarif+json" {
		t.Errorf("the file is sent as %q, want application/sarif+json", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="alpha.sarif"` {
		t.Errorf("the file is sent with %q, want an attachment named alpha.sarif", got)
	}
	valid(t, rec.Body.Bytes())
	location := func(file string) string {
		return `[{"physicalLocation": {"artifactLocation": {"uri": "` + file + `"}, "region": {"startLine": 42, "startColumn": 1, "endLine": 42, "endColumn": 10}}}]`
	}
	want := `{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs": [{
			"tool": {"driver": {
				"name": "quorum",
				"semanticVersion": "0.18.0",
				"informationUri": "https://this-is-tobi.com/quorum/introduction",
				"rules": [{
					"id": "quorum/code-review",
					"shortDescription": {"text": "A finding of quorum's code-review profile"},
					"fullDescription": {"text": "A finding the code-review profile's research reported, which its panel of blind voters kept or left unreviewed: a claim about the code that a person checks."},
					"help": {"text": "Its level says what the finding does to the review: error at or above the profile's fail-on level, high; warning for another kept high or medium finding and an unreviewed one; note for low. The review's summary holds its evidence."},
					"defaultConfiguration": {"level": "warning"}
				}]
			}},
			"results": [
				{
					"ruleId": "quorum/code-review", "ruleIndex": 0, "level": "error",
					"message": {"text": "HIGH, kept by 3 of 3 lenses. logic-error: The claim about a."},
					"locations": ` + location("src/a.ts") + `,
					"partialFingerprints": {"quorumFingerprint/v1": "6161616161616161:1"},
					"baselineState": "new",
					"suppressions": [],
					"properties": {
						"finding": 1, "list": "kept", "judgement": "undecided",
						"votes": [{"lens": "real", "keep": true}, {"lens": "introduced", "keep": true}, {"lens": "consequential", "keep": true}]
					}
				},
				{
					"ruleId": "quorum/code-review", "ruleIndex": 0, "level": "warning",
					"message": {"text": "UNREVIEWED, kept by 0 of 3 lenses, 2 votes failed. logic-error: The claim about b."},
					"locations": ` + location("src/b.ts") + `,
					"partialFingerprints": {"quorumFingerprint/v1": "6262626262626262:1"},
					"baselineState": "new",
					"suppressions": [],
					"properties": {
						"finding": 3, "list": "unreviewed", "judgement": "undecided",
						"votes": [{"lens": "real", "keep": false}, {"lens": "introduced", "keep": false, "failure": "timeout"}, {"lens": "consequential", "keep": false, "failure": "timeout"}]
					}
				}
			],
			"properties": {"project": "alpha", "exportedBy": "quorum-platform", "exportedAt": "2026-12-23T09:00:00Z", "commit": "` + head + `", "leftOut": {}}
		}]
	}`
	if got, want := indented(t, rec.Body.Bytes()), indented(t, []byte(want)); got != want {
		t.Errorf("the file is\n%s\nwant\n%s", got, want)
	}
}

// indented is a JSON document with its keys in order, so that two compare as text.
func indented(t *testing.T, raw []byte) string {
	t.Helper()
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%v: %.500s", err, raw)
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestAProjectWithNothingToSayIsAFileOfNoResult(t *testing.T) {
	e := newEnv(t)
	for name, prepare := range map[string]func(){
		"no run":          func() {},
		"nothing it kept": func() { e.upload(in("a", discarded)) },
	} {
		prepare()
		got, content := e.export("")
		if !bytes.Contains(content, []byte(`"results":[]`)) || len(got.Runs) != 1 || got.Runs[0].Properties.Commit != "" {
			t.Errorf("with %s the file is %s", name, content)
		}
	}
}

func TestADismissedFindingIsNoResultByDefault(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"), at("b", "high"), at("c", "medium"), at("d", "low"), at("e", "high"), in("f", discarded))
	e.decide("a", `{"axis":"judgement","value":"true"}`)
	e.decide("b", `{"axis":"judgement","value":"false","reason":"wrong-claim","note":"The caller checks it: ask @octocat."}`)
	e.decide("c", `{"axis":"judgement","value":"not-exploitable","reason":"mitigated"}`)
	e.decide("d", `{"axis":"suppression","value":"suppressed","note":"Until the rewrite."}`)

	got, _ := e.export("")
	if got.files() != "e a" {
		t.Errorf("the file holds %q, want e and a: what people set aside is left out", got.files())
	}
	if judged := got.of(t, "a").Properties.Judgement; judged != "true" {
		t.Errorf("a is said to be judged %q, want true", judged)
	}
	if want := map[string]int{"set-aside": 3}; !maps.Equal(got.Runs[0].Properties.LeftOut, want) {
		t.Errorf("the file says it left out %v, want %v", got.Runs[0].Properties.LeftOut, want)
	}

	// Asked for, each carries one suppression, and what nobody set aside says that it carries none.
	got, content := e.export("?suppressed=true")
	if got.files() != "e b a c d" || len(got.Runs[0].Properties.LeftOut) != 0 {
		t.Errorf("with those set aside the file holds %q and left out %v, want e b a c d and nothing", got.files(), got.Runs[0].Properties.LeftOut)
	}
	for letter, want := range map[string]string{
		"a": "", "e": "",
		"b": "Judged false: wrong-claim. The caller checks it: ask <U+0040>octocat.",
		"c": "Judged not exploitable: mitigated.",
		"d": "Suppressed. Until the rewrite.",
	} {
		r := got.of(t, letter)
		switch {
		case want == "" && (r.Suppressions == nil || len(r.Suppressions) != 0):
			t.Errorf("%s carries %+v, want an empty list, since none at all would say nothing", letter, r.Suppressions)
		case want != "" && (len(r.Suppressions) != 1 || r.Suppressions[0].Kind != "external" || r.Suppressions[0].Status != "accepted" || r.Suppressions[0].Justification != want):
			t.Errorf("%s carries %+v, want one accepted external suppression that says %q", letter, r.Suppressions, want)
		}
	}
	if regexp.MustCompile(`\btia\b`).Match(content) || bytes.Contains(content, []byte(e.tiaPerson.ID.String())) {
		t.Errorf("the file names the person who decided: %s", content)
	}
}

// A finding that is judged and suppressed carries one suppression, the judgement's: it says why the finding is no work.
func TestAFindingSetAsideTwiceCarriesOneSuppression(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"))
	e.decide("a", `{"axis":"suppression","value":"suppressed"}`)
	e.decide("a", `{"axis":"judgement","value":"false","reason":"wrong-claim"}`)

	got, _ := e.export("?suppressed=true")

	if carried := got.of(t, "a").Suppressions; len(carried) != 1 || carried[0].Justification != "Judged false: wrong-claim." {
		t.Errorf("it carries %+v, want the judgement's alone", carried)
	}
	if got, _ := e.export(""); len(got.Runs[0].Results) != 0 || got.Runs[0].Properties.LeftOut["set-aside"] != 1 {
		t.Errorf("left out it is counted %v, want once", got.Runs[0].Properties.LeftOut)
	}
}

// The level is quorum's own: an error for a kept finding at or above its profile's failOn in its run, a note for another of low
// confidence, and else a warning.
func TestTheLevelsAreQuorums(t *testing.T) {
	for gate, want := range map[string]string{
		"high":   "high=error medium=warning low=note unreviewed=warning",
		"medium": "high=error medium=error low=note unreviewed=warning",
		"low":    "high=error medium=error low=error unreviewed=warning",
		"none":   "high=warning medium=warning low=note unreviewed=warning",
	} {
		t.Run(gate, func(t *testing.T) {
			e := newEnv(t)
			e.send(e.result(failOn(gate), at("a", "high"), at("b", "medium"), at("c", "low"), in("d", unreviewed)))

			got, _ := e.export("")

			said := fmt.Sprintf("high=%s medium=%s low=%s unreviewed=%s", got.of(t, "a").Level, got.of(t, "b").Level, got.of(t, "c").Level, got.of(t, "d").Level)
			if said != want {
				t.Errorf("the levels are %s, want %s", said, want)
			}
			help := map[bool]string{
				false: "error at or above the profile's fail-on level, " + gate + ";",
				true:  "the profile is advisory, so no finding is an error;",
			}[gate == "none"]
			if text := got.Runs[0].Tool.Driver.Rules[0].Help.Text; !strings.Contains(text, help) {
				t.Errorf("the rule's help is %q, want it to say %q", text, help)
			}
		})
	}
}

// Each finding's level is of the run it was last seen in, and the rule's help of the newest of them.
func TestALevelIsOfTheRunOfItsFinding(t *testing.T) {
	e := newEnv(t)
	e.send(e.result(failOn("medium"), at("a", "medium")))
	e.send(e.result(failOn("high"), at("b", "medium")))

	got, _ := e.export("")

	if a, b := got.of(t, "a").Level, got.of(t, "b").Level; a != "error" || b != "warning" {
		t.Errorf("a, of the run that fails at medium, is %s, and b, of the one that fails at high, %s: want error and warning", a, b)
	}
	if text := got.Runs[0].Tool.Driver.Rules[0].Help.Text; !strings.Contains(text, "level, high;") {
		t.Errorf("the rule's help is %q, want the newest run's level", text)
	}
}

func TestTheResultsAreByLevelAndThenTheNewestFirst(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "low"), at("b", "high"), at("c", "medium"))
	e.clock.Advance(time.Hour)
	// The platform dates a run by the database's clock, so the second is given its hour by hand.
	e.upload(in("d", unreviewed), at("e", "high"), at("f", "low"))
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update findings set last_seen_at = last_seen_at + interval '1 hour' where last_run = 2")
	})

	if got, _ := e.export(""); got.files() != "e b d c f a" {
		t.Errorf("the results are of %s, want e b d c f a", got.files())
	}
}

func TestOneFindingIsOneResult(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"), at("b", "high"), at("c", "high"), in("d", discarded), in("e", discarded))
	e.merge("b", "a")
	e.decide("c", `{"axis":"lifecycle","value":"resolved"}`)
	e.decide("d", `{"axis":"judgement","value":"true"}`)

	got, _ := e.export("")

	if got.files() != "a d" {
		t.Errorf("the file holds %s, want a, of which b is an alias, and d, which a person judged true: c is resolved and e discarded", got.files())
	}
	if r := got.of(t, "d"); r.Level != "warning" || r.Properties.List != "discarded" || r.Message.Text != "JUDGED TRUE, kept by 0 of 3 lenses. logic-error: The claim about d." {
		t.Errorf("the discarded finding a person judged true is %+v", r)
	}
	if n := len(got.Runs[0].Properties.LeftOut); n != 0 {
		t.Errorf("the file says it left out %v: an alias, a resolved and a discarded finding are none it could hold", got.Runs[0].Properties.LeftOut)
	}
}

func TestAnExpiredSuppressionIsNone(t *testing.T) {
	for name, decision := range map[string]string{
		"a suppression":             `{"axis":"suppression","value":"suppressed"}`,
		"a not exploitable verdict": `{"axis":"judgement","value":"not-exploitable","reason":"mitigated"}`,
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.upload(at("a", "high"))
			e.decide("a", decision)
			var ends time.Time
			e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&ends}, "select expires_at from decisions") })

			e.clock.Advance(ends.Sub(e.clock.Now()) - time.Second)
			if got, _ := e.export(""); got.files() != "" || got.Runs[0].Properties.LeftOut["set-aside"] != 1 {
				t.Errorf("the second before it ends the file holds %q", got.files())
			}
			e.clock.Advance(time.Second)
			got, _ := e.export("?suppressed=true")
			if r := got.of(t, "a"); len(r.Suppressions) != 0 || r.Properties.Judgement != "undecided" {
				t.Errorf("once it ended the result carries %+v and is judged %s, want none and undecided", r.Suppressions, r.Properties.Judgement)
			}
			if got, _ := e.export(""); got.files() != "a" || len(got.Runs[0].Properties.LeftOut) != 0 {
				t.Errorf("once it ended the file holds %q and left out %v, want a, and nothing left out", got.files(), got.Runs[0].Properties.LeftOut)
			}
		})
	}
}

// GitHub tells the files of one commit apart by their category, and its action takes the one its job names only for a file that
// names none: with an id here, the files of two projects of one repository would each take the other's place.
func TestTheFileLeavesItsCategoryToTheJob(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"))
	if _, content := e.export(""); bytes.Contains(content, []byte("automationDetails")) {
		t.Errorf("the file names its category: %s", content)
	}
}

// new is a finding that the last run on the default branch is the first to have seen, and the commit is that run's.
func TestTheBaselineIsTheLastRunOfTheDefaultBranch(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"))
	e.send(e.result(func(doc map[string]any) {
		doc["meta"].(map[string]any)["source"].(map[string]any)["head"] = strings.Repeat("4", 40)
	}, at("a", "high"), at("b", "high")))
	e.upload(at("c", "high"))
	said := func() string {
		got, _ := e.export("")
		return fmt.Sprintf("a=%s b=%s c=%s %.4s", got.of(t, "a").BaselineState, got.of(t, "b").BaselineState, got.of(t, "c").BaselineState, got.Runs[0].Properties.Commit)
	}

	if got, want := said(), "a=unchanged b=unchanged c=unchanged "; got != want {
		t.Errorf("with uploads alone, which are of no branch, the results are %s, want %s", got, want)
	}
	e.fromCI(1, "main", "push")
	e.fromCI(2, "main", "schedule")
	e.fromCI(3, "topic", "push")
	if got, want := said(), "a=unchanged b=new c=unchanged 4444"; got != want {
		t.Errorf("the results are %s, want %s: run 2 is the last on main", got, want)
	}
	// A project that names no default branch has none, even for a job whose token names none.
	e.AsOwner(func(o platformtest.Owner) { o.Exec("update projects set default_branch = ''") })
	e.fromCI(3, "", "push")
	if got, want := said(), "a=unchanged b=unchanged c=unchanged "; got != want {
		t.Errorf("with no default branch the results are %s, want %s", got, want)
	}
}

func TestEveryLocationIsValidWhateverTheFinding(t *testing.T) {
	e := newEnv(t)
	hidden := string(rune(0x202E))
	file := func(name string, more ...any) func(v map[string]any) {
		return func(v map[string]any) {
			v["file"] = name
			for i := 0; i+1 < len(more); i += 2 {
				v[more[i].(string)] = more[i+1]
			}
		}
	}
	e.upload(
		at("a", "high").with(file("line0.js", "line", 0)),
		at("b", "high").with(file("removed.js", "evidence", "-gone()\n+kept()", "evidenceRow", 0)),
		at("c", "high").with(file("tabs.js", "evidence", "+\t\tx", "evidenceRow", 0)),
		at("d", "high").with(file("wide.js", "evidence", " "+string(rune(0x1F600))+"x", "evidenceRow", 0)),
		at("e", "high").with(file("a b/c%d#e?f.js")),
		at("f", "high").with(file("x"+hidden+".js")),
		at("g", "high").with(file("c:x/y.js")),
		at("h", "high").with(file("..a/b...js")),
		at("i", "high").with(file("empty.js", "evidence", "+", "evidenceRow", 0)),
		// None of these is a place in a repository.
		at("j", "high").with(file("/abs/x.js")),
		at("k", "high").with(file("a//b.js")),
		at("l", "high").with(file("../x.js")),
		at("m", "high").with(file("a/./b.js")),
		at("n", "high").with(file("a/..")),
		at("o", "high").with(file("dir/")),
		at("p", "high").with(file("")),
	)

	got, _ := e.export("")

	regions := map[string]string{}
	for _, r := range got.Runs[0].Results {
		region := r.Locations[0].PhysicalLocation.Region
		regions[r.uri()] = fmt.Sprintf("%d:%d-%d:%d", region.StartLine, region.StartColumn, region.EndLine, region.EndColumn)
	}
	want := map[string]string{
		"line0.js": "1:1-1:10", "removed.js": "42:1-42:1", "tabs.js": "42:1-42:4", "wide.js": "42:1-42:4", "empty.js": "42:1-42:1",
		"a%20b/c%25d%23e%3Ff.js": "42:1-42:10", "x%E2%80%AE.js": "42:1-42:10", "c%3Ax/y.js": "42:1-42:10", "..a/b...js": "42:1-42:10",
	}
	if !maps.Equal(regions, want) {
		t.Errorf("the results are at %v, want %v", regions, want)
	}
	if left := got.Runs[0].Properties.LeftOut; !maps.Equal(left, map[string]int{"no-path": 7}) {
		t.Errorf("the file says it left out %v, want the 7 whose file is no place in a repository", left)
	}
}

// A finding that people set aside and whose file is no place is left out for the first reason, and for the second when those set
// aside are asked for: once in either file.
func TestAFindingIsLeftOutForOneReason(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"), at("b", "high"))
	e.decide("a", `{"axis":"judgement","value":"false","reason":"wrong-claim"}`)
	e.AsOwner(func(o platformtest.Owner) { o.Exec("update findings set file = '../a.ts' where file = 'src/a.ts'") })

	for query, want := range map[string]map[string]int{"": {"set-aside": 1}, "?suppressed=true": {"no-path": 1}} {
		got, _ := e.export(query)
		if left := got.Runs[0].Properties.LeftOut; got.files() != "b" || !maps.Equal(left, want) {
			t.Errorf("asked with %q the file holds %q and left out %v, want b and %v", query, got.files(), left, want)
		}
	}
}

// What a model or a scanner wrote links nothing, hides nothing and is no command of a runner that prints the file.
func TestTextIsInertInTheSARIF(t *testing.T) {
	e := newEnv(t)
	var corpus struct {
		Inputs []struct{ Name, Input string }
	}
	raw, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "xss-corpus.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	hostile := "@octocat #12 https://example.com/x" + string(rune(0x202E)) + "\x1b[31m\n::error::x ##[add-mask]y"
	claims := []string{hostile}
	for _, input := range corpus.Inputs {
		claims = append(claims, input.Input)
	}
	var findings []found
	for i, claim := range claims {
		findings = append(findings, at(string(rune('a'+i)), "high").with(func(v map[string]any) { v["summary"], v["category"] = claim, "a@b #7" }))
	}
	findings = append(findings, at("z", "high").with(func(v map[string]any) {
		v["foundBy"] = map[string]any{"kind": "scanner", "report": 0, "scanner": "Semgrep @oss", "ruleId": "r#1", "level": "error"}
	}), at("y", "high").with(func(v map[string]any) {
		v["rule"] = "no-early-return"
		v["votes"].([]any)[0].(map[string]any)["angle"] = "ask @octocat"
	}))
	e.send(e.result(func(doc map[string]any) {
		failOn("high")(doc)
		scanned(doc)
	}, findings...))

	got, content := e.export("")

	if len(got.Runs[0].Results) != len(findings) {
		t.Fatalf("%d results of %d findings", len(got.Runs[0].Results), len(findings))
	}
	for _, r := range got.Runs[0].Results {
		text := r.Message.Text
		if strings.ContainsAny(text, "\n\x1b"+string(rune(0x202E))) || strings.Contains(text, "://") || strings.Contains(text, " @") || strings.Contains(text, " #1") {
			t.Errorf("a message holds what a viewer links or cannot see: %q", text)
		}
	}
	if text, want := got.of(t, "a").Message.Text, "HIGH, kept by 3 of 3 lenses. a@b <U+0023>7: <U+0040>octocat <U+0023>12 https<U+003A>//example.com/x<U+202E><U+001B>[31m<U+000A>::error::x ##[add-mask]y"; text != want {
		t.Errorf("the hostile claim reads %q, want %q", text, want)
	}
	if text, want := got.of(t, "z").Message.Text, "HIGH, kept by 3 of 3 lenses, reported by Semgrep <U+0040>oss rule r<U+0023>1: The claim about z."; text != want {
		t.Errorf("the scanner's finding reads %q, want %q", text, want)
	}
	if text, want := got.of(t, "y").Message.Text, "HIGH, kept by 3 of 3 lenses. logic-error, rule no-early-return: The claim about y."; text != want {
		t.Errorf("the finding of a rule reads %q, want %q", text, want)
	}
	if lens := got.of(t, "y").Properties.Votes[0]["lens"]; lens != "ask <U+0040>octocat" {
		t.Errorf("a lens is written %q", lens)
	}
	if bytes.Contains(content, []byte("##[")) || bytes.Contains(content, []byte("\n")) {
		t.Error("the file holds a runner's command, or a line it could begin on")
	}
	if bytes.Contains(content, []byte("What the voter")) {
		t.Error("the file holds a voter's reasoning")
	}
}

// scanned gives a result the report its scanner's finding is of.
func scanned(doc map[string]any) {
	report := fixtureReport()
	doc["meta"].(map[string]any)["context"].(map[string]any)["reports"] = []any{report}
}

func TestAPublicProjectSaysWhatItLacks(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"))
	if got, _ := e.export(""); got.Runs[0].Properties.PublicViews != "" {
		t.Errorf("of full results alone the file says %q", got.Runs[0].Properties.PublicViews)
	}
	e.send(marshal(t, fixture(t, "public-view.json")))

	got, _ := e.export("")

	if said, want := got.Runs[0].Properties.PublicViews, "1 of 2 runs are public views, which withhold their discarded findings."; said != want {
		t.Errorf("the file says %q, want %q", said, want)
	}
	if len(got.Runs[0].Results) < 2 {
		t.Errorf("the file holds %d results, want the public view's beside the full result's", len(got.Runs[0].Results))
	}
	version := got.Runs[0].Tool.Driver.SemanticVersion

	// A result the platform could not read says nothing of the project, neither how many runs it has nor what wrote the newest.
	e.upload()
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update runs set status = 'stored-unread', view = 'public', quorum_version = '99.0.0' where number = 3")
	})
	got, _ = e.export("")
	if said, want := got.Runs[0].Properties.PublicViews, "1 of 2 runs are public views, which withhold their discarded findings."; said != want {
		t.Errorf("beside a run that was not read the file says %q, want %q", said, want)
	}
	if said := got.Runs[0].Tool.Driver.SemanticVersion; said != version {
		t.Errorf("beside a run that was not read the file is of quorum %s, want %s", said, version)
	}
}

// The findings a file has no room for are the lowest and the ones last seen first, and are counted all the same.
func TestTheRoomOfAFileGoesToTheHighestLevels(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "low"), at("b", "high"), at("c", "medium"), at("d", "low"), in("e", discarded))
	var chosen db.ExportedFindingsRow
	if err := e.Store.WithOrgRead(t.Context(), func(q *db.Queries) error {
		var err error
		chosen, err = q.ExportedFindings(t.Context(), db.ExportedFindingsParams{Project: e.alpha, Room: 3, At: e.clock.Now()})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	var files string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&files}, "select string_agg(f.file, ' ' order by array_position($1::uuid[], f.id)) from findings f where f.id = any($1::uuid[])", chosen.Findings)
	})
	if files != "src/b.ts src/c.ts src/d.ts" || !slices.Equal(chosen.Levels, []int32{0, 1, 2}) || chosen.InAll != 4 {
		t.Errorf("of %d findings a file with room for 3 holds %s of the levels %v, want of 4 b, c and d of 0, 1 and 2", chosen.InAll, files, chosen.Levels)
	}
}

func TestNoFileLeavesWithoutItsEntry(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"), at("b", "high"))
	e.decide("b", `{"axis":"judgement","value":"false","reason":"wrong-claim"}`)
	last := func() (n int, actor, object, project, detail string) {
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&n}, "select count(*) from audit_entries where action = 'export.made'")
			o.Scan([]any{&actor, &object, &project, &detail}, `select concat_ws(' ', actor_type, actor_id), concat_ws(' ', object_type, object_id), project_id::text, detail::text
				from audit_entries where action = 'export.made' order by seq desc limit 1`)
		})
		return n, actor, object, project, detail
	}

	for i, tc := range []struct {
		query, format string
	}{
		{"", `{"format": "sarif", "sha256": %q, "leftOut": 1, "results": 1, "suppressed": false}`},
		{"?suppressed=true", `{"format": "sarif", "sha256": %q, "leftOut": 0, "results": 2, "suppressed": true}`},
	} {
		_, content := e.export(tc.query)
		n, actor, object, project, detail := last()
		if n != i+1 || actor != "person "+e.tiaPerson.ID.String() || object != "project "+e.alpha.String() || project != e.alpha.String() {
			t.Errorf("the export is entry %d, by %s, on %s of %s", n, actor, object, project)
		}
		if want := fmt.Sprintf(tc.format, sha256Of(content)); detail != want {
			t.Errorf("the entry says %s, want %s", detail, want)
		}
	}

	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`create function refuse() returns trigger language plpgsql as $$ begin raise exception 'the trail takes no entry'; end $$`)
		o.Exec(`create trigger refuse before insert on audit_entries for each row execute function refuse()`)
	})
	if rec := e.get(e.tia, ""); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "src/a.ts") {
		t.Errorf("an export whose entry fails answered %d %q, want 500 and nothing of the file", rec.Code, rec.Body)
	}
}

func TestAThirdExportWaits(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"))
	// Two exports are made and wait for the end of the trail, which the test holds: each has a place among the two.
	tx, err := e.DB.Connect(t, e.DB.OwnerConfig).Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), "lock table audit_entries in access exclusive mode"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	made := make([]*httptest.ResponseRecorder, 2)
	for i := range made {
		wg.Go(func() { made[i] = e.get(e.tia, "") })
	}
	watch := e.DB.Super(t)
	platformtest.WaitFor(t, func() bool {
		var waiting int
		err := watch.QueryRow(t.Context(),
			"select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and state = 'active'", e.DB.Name).Scan(&waiting)
		return err == nil && waiting >= 2
	})

	// The third asks for the other kind of file, which takes a place among the same two. Were it let through it would be answered that
	// there is no case.
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- e.getCases(e.tia, tune) }()
	var third *httptest.ResponseRecorder
	select {
	case third = <-answered:
	case <-time.After(10 * time.Second):
		t.Fatal("the third export was neither made nor refused within 10 seconds, though two hold the places")
	}

	if body := platformtest.ProblemOf(t, third); third.Code != http.StatusServiceUnavailable || body["code"] != "export.busy" || body["title"] != "Two exports are being made: try again in a few seconds." {
		t.Errorf("the third answered %d %v, want 503 export.busy", third.Code, body)
	}
	if got := third.Header().Get("Retry-After"); got != "5" {
		t.Errorf("Retry-After is %q, want 5", got)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	for i, rec := range made {
		if rec.Code != http.StatusOK {
			t.Errorf("export %d answered %d %q, want 200", i+1, rec.Code, rec.Body)
		}
	}
	if rec := e.get(e.tia, ""); rec.Code != http.StatusOK {
		t.Errorf("an export after the two answered %d %q, want 200: their places are free again", rec.Code, rec.Body)
	}
}

func TestWhoMayExportAndOfWhat(t *testing.T) {
	e := newEnv(t)
	if rec := e.get(e.vic, ""); rec.Code != http.StatusForbidden {
		t.Errorf("a viewer's export answered %d, want 403", rec.Code)
	}
	if rec := e.Do(http.MethodGet, "/v1/projects/nothing/exports/sarif", e.tia, ""); rec.Code != http.StatusNotFound || platformtest.ProblemOf(t, rec)["code"] != "project.not-found" {
		t.Errorf("the export of a project that is not there answered %d %q, want 404", rec.Code, rec.Body)
	}
	if n := e.count("select count(*) from audit_entries where action = 'export.made'"); n != 0 {
		t.Errorf("%d entries of files that were never made", n)
	}
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update projects set archived_at = now(), archived_by = $1", e.tiaPerson.ID)
	})
	if rec := e.get(e.tia, ""); rec.Code != http.StatusOK {
		t.Errorf("the export of an archived project, which is read as it was, answered %d %q, want 200", rec.Code, rec.Body)
	}
}

// Another project's findings are never in the file, whatever they share with the project's.
func TestTheExportIsOfTheProjectAlone(t *testing.T) {
	e := newEnv(t)
	e.upload(at("a", "high"))
	e.AddProject("beta")
	if rec := e.Do(http.MethodPost, "/v1/projects/beta/runs", e.tia, e.result(failOn("high"), at("a", "high"), at("b", "high"))); rec.Code != http.StatusCreated {
		t.Fatalf("the upload answered %d %q", rec.Code, rec.Body)
	}
	if got, _ := e.export(""); got.files() != "a" {
		t.Errorf("the file of alpha holds %s, want a", got.files())
	}
}

// The schema's file is the one its README says, so that a change of it is seen.
func TestTheSchemaIsTheOneItsReadmeNames(t *testing.T) {
	readme, err := os.ReadFile(filepath.Join("testdata", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	held, err := filepath.Glob(filepath.Join("testdata", "*.json"))
	if err != nil || len(held) == 0 {
		t.Fatalf("no schema is held: %v", err)
	}
	for _, path := range held {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(file)
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		row := slices.IndexFunc(strings.Split(string(readme), "\n"), func(line string) bool {
			return strings.Contains(line, filepath.Base(path)) && strings.Contains(line, sha256Of(content))
		})
		if row == -1 {
			t.Errorf("the README names no %s with the SHA-256 %s", filepath.Base(path), sha256Of(content))
		}
	}
}
