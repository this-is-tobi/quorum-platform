package labels_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// The lists of a result, which are what an item must not tell apart.
const (
	kept       = "kept"
	discarded  = "discarded"
	unreviewed = "unreviewed"
)

// env is a platform with a project, and two people who label its findings.
type env struct {
	*platformtest.Platform
	tia, bob             *http.Cookie
	tiaPerson, bobPerson authn.Principal
	results              int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject("alpha")
	e := &env{Platform: p}
	e.tia, e.tiaPerson = p.SignIn("tia", authz.Triager)
	e.bob, e.bobPerson = p.SignIn("bob", authz.Triager)
	return e
}

// found is a verdict of a result: the finding it is of, by a letter, the list it is in and what it claims.
type found struct {
	letter string
	list   string
	claim  string
	edit   func(v map[string]any)
}

func finding(letter, list string) found {
	return found{letter: letter, list: list, claim: "The claim about " + letter + "."}
}

// vote is a lens's vote as a result writes it.
func vote(lens string, keep bool, reasoning string) map[string]any {
	return map[string]any{"angle": lens, "vote": map[string]any{"keep": keep, "reasoning": reasoning}, "error": nil, "failure": nil}
}

func failedVote(lens string) map[string]any {
	return map[string]any{"angle": lens, "vote": nil, "error": "the request timed out", "failure": map[string]any{"kind": "timeout"}}
}

func fixture(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", "minimal.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// verdict is minimal.json's, as each list holds one: the same code in the same place, whatever the panel said of it.
func (f found) verdict(t *testing.T) map[string]any {
	t.Helper()
	v := fixture(t)["kept"].([]any)[0].(map[string]any)
	v["fingerprint"] = strings.Repeat(fmt.Sprintf("%02x", f.letter[0]), 8) + ":1"
	v["summary"] = f.claim
	v["relatedCode"] = map[string]any{
		"excerpts": []any{
			map[string]any{"file": "src/respond.ts", "start": 10, "end": 24, "kind": "definition", "name": "respond", "bytes": 412},
			map[string]any{"file": "src/server.ts", "start": 31, "end": 40, "kind": "caller", "name": "handle", "bytes": 233, "cut": true},
		},
		"dropped": map[string]any{
			"leftToDiff": 0, "tooCommon": 1, "member": 0, "moreNames": 0, "pastCap": 0, "notSource": 0, "held": 0, "overRoom": 0, "unreadable": 0,
		},
	}
	switch f.list {
	case discarded:
		delete(v, "confidence")
		v["keptVotes"], v["votes"] = 1, []any{vote("real", true, "It reads so."), vote("introduced", false, "It was there before."), vote("consequential", false, "Nobody calls it.")}
	case unreviewed:
		delete(v, "confidence")
		v["keptVotes"], v["votes"] = 0, []any{failedVote("real"), failedVote("introduced"), failedVote("consequential")}
	}
	if f.edit != nil {
		f.edit(v)
	}
	return v
}

// result is a result that holds the findings, unlike any before it.
func (e *env) result(edit func(doc map[string]any), findings ...found) string {
	e.T.Helper()
	t := e.T.(*testing.T)
	e.results++
	doc := fixture(t)
	lists := map[string][]any{kept: {}, discarded: {}, unreviewed: {}}
	for _, f := range findings {
		lists[f.list] = append(lists[f.list], f.verdict(t))
	}
	for list, verdicts := range lists {
		doc[list] = verdicts
	}
	doc["meta"].(map[string]any)["durationMs"] = e.results
	if edit != nil {
		edit(doc)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func (e *env) upload(findings ...found) {
	e.T.Helper()
	e.uploadTo("alpha", e.result(nil, findings...))
}

func (e *env) uploadTo(project, body string) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/"+project+"/runs", e.tia, body); rec.Code != http.StatusCreated {
		e.T.Fatalf("the upload answered %d %q, want 201", rec.Code, rec.Body)
	}
}

// uploadPublic sends the public view of the one kept finding of the fixture, whose fingerprint is not one of the letters'.
func (e *env) uploadPublic() {
	e.T.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", "public-view.json"))
	if err != nil {
		e.T.Fatal(err)
	}
	e.uploadTo("alpha", string(data))
}

// queue is what the platform answers of the findings left to label, with the item as it was sent.
type queue struct {
	Item        map[string]any `json:"item"`
	Answered    int            `json:"answered"`
	Left        int            `json:"left"`
	PublicViews int            `json:"publicViews"`
	raw         string
}

func (e *env) next(cookie *http.Cookie, after string) queue {
	e.T.Helper()
	target := "/v1/projects/alpha/audit-queue"
	if after != "" {
		target += "?after=" + after
	}
	rec := e.Do(http.MethodGet, target, cookie, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("GET %s answered %d %q, want 200", target, rec.Code, rec.Body)
	}
	out := queue{raw: rec.Body.String()}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.T.Fatal(err)
	}
	return out
}

func (q queue) finding() string    { return q.Item["finding"].(string) }
func (q queue) occurrence() string { return q.Item["occurrence"].(string) }
func (q queue) claim() string      { return q.Item["claim"].(string) }

// answered is a stored answer as the platform sends it back.
type answered struct {
	Number  int    `json:"number"`
	Stage   string `json:"stage"`
	Answer  string `json:"answer"`
	Run     int    `json:"run"`
	Verdict struct {
		List  string           `json:"list"`
		Level string           `json:"level"`
		Votes []map[string]any `json:"votes"`
	} `json:"verdict"`
	Judgement         map[string]any `json:"judgement"`
	JudgementDecision string         `json:"judgementDecision"`
}

func (e *env) post(cookie *http.Cookie, occurrence, stage, answer string) (int, string) {
	e.T.Helper()
	rec := e.Do(http.MethodPost, "/v1/projects/alpha/audit-answers", cookie,
		fmt.Sprintf(`{"occurrence":%q,"stage":%q,"answer":%q,"elapsedMs":41000}`, occurrence, stage, answer))
	return rec.Code, rec.Body.String()
}

func (e *env) answer(cookie *http.Cookie, occurrence, stage, answer string) answered {
	e.T.Helper()
	code, body := e.post(cookie, occurrence, stage, answer)
	if code != http.StatusCreated {
		e.T.Fatalf("the answer was answered %d %q, want 201", code, body)
	}
	var out answered
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		e.T.Fatal(err)
	}
	return out
}

// refused holds an answer to a refusal of the status and the code.
func (e *env) refused(cookie *http.Cookie, occurrence, stage, answer string, status int, code string) {
	e.T.Helper()
	got, body := e.post(cookie, occurrence, stage, answer)
	var refusal struct{ Code string }
	_ = json.Unmarshal([]byte(body), &refusal)
	if got != status || refusal.Code != code {
		e.T.Errorf("the answer was answered %d %q, want %d %s", got, body, status, code)
	}
}

// walk is the claims the person meets when they skip every finding, from the first until one comes back.
func (e *env) walk(cookie *http.Cookie) []string {
	e.T.Helper()
	var claims []string
	at := e.next(cookie, "")
	for range at.Left {
		claims = append(claims, at.claim())
		at = e.next(cookie, at.finding())
	}
	return claims
}

func (e *env) decide(cookie *http.Cookie, number int, decision string) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", number), cookie, decision); rec.Code != http.StatusCreated {
		e.T.Fatalf("the decision answered %d %q, want 201", rec.Code, rec.Body)
	}
}

// numberOf is the number the project gave the finding of the claim.
func (e *env) numberOf(claim string) int {
	e.T.Helper()
	var number int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&number}, "select distinct f.number from findings f join occurrences o on o.finding_id = f.id where o.summary = $1", claim)
	})
	return number
}

// merge makes the finding of one claim an alias of the finding of another, as a confirm does.
func (e *env) merge(alias, canonical string) {
	e.T.Helper()
	from, into := e.numberOf(alias), e.numberOf(canonical)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update findings set merged_into = (select id from findings where number = $1), merged_at = now() where number = $2", into, from)
	})
}

const (
	claimA = "The claim about a."
	claimB = "The claim about b."
	claimC = "The claim about c."
)

func TestTheItemSaysNothingOfThePanel(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept), finding("b", discarded), finding("c", unreviewed))
	want := []string{"category", "citedRow", "claim", "commit", "evidence", "file", "finding", "line", "occurrence", "profile", "relatedCode"}

	items := func() map[string]map[string]any {
		seen := map[string]map[string]any{}
		at := e.next(e.tia, "")
		for range at.Left {
			for _, said := range []string{"kept", "discarded", "unreviewed", "high", "vote", "real", "introduced", "consequential", "timed out", "reads so", "skips the call", "number", "tooCommon"} {
				if strings.Contains(at.raw, said) {
					t.Errorf("the answer says %q before the person has: %s", said, at.raw)
				}
			}
			if keys := slices.Sorted(maps.Keys(at.Item)); !slices.Equal(keys, want) {
				t.Errorf("the item of %s has the keys %v, want %v", at.claim(), keys, want)
			}
			seen[at.claim()] = at.Item
			at = e.next(e.tia, at.finding())
		}
		return seen
	}
	alike := func(seen map[string]map[string]any) {
		t.Helper()
		if len(seen) != 3 {
			t.Fatalf("met %d findings, want the kept, the discarded and the unreviewed one", len(seen))
		}
		plain := func(item map[string]any) string {
			item = maps.Clone(item)
			for _, own := range []string{"finding", "occurrence", "claim"} {
				delete(item, own)
			}
			out, err := json.Marshal(item)
			if err != nil {
				t.Fatal(err)
			}
			return string(out)
		}
		for claim, item := range seen {
			if plain(item) != plain(seen[claimA]) {
				t.Errorf("the item of %s is %s, and the kept one's %s: they differ in more than the claim", claim, plain(item), plain(seen[claimA]))
			}
		}
	}

	before := items()
	alike(before)

	// What another person decided, and that they answered, changes nothing of what this one is sent.
	for claim, decision := range map[string]string{
		claimA: `{"axis":"judgement","value":"false","reason":"wrong-claim"}`,
		claimB: `{"axis":"suppression","value":"suppressed"}`,
		claimC: `{"axis":"lifecycle","value":"resolved"}`,
	} {
		e.decide(e.bob, e.numberOf(claim), decision)
	}
	after := items()
	alike(after)
	for claim := range before {
		if fmt.Sprint(before[claim]) != fmt.Sprint(after[claim]) {
			t.Errorf("the item of %s is %v once another person decided, and was %v", claim, after[claim], before[claim])
		}
	}
}

func TestTheQueryOfAnItemReadsNothingOfThePanel(t *testing.T) {
	code, err := os.ReadFile(filepath.Join("..", "store", "db", "labels.sql.go"))
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(string(code), "const labelItem = `")
	query, _, ended := strings.Cut(after, "`")
	if !found || !ended {
		t.Fatal("the generated code holds no query named LabelItem")
	}
	for _, word := range []string{"list", "confidence", "votes", "kept_votes", "total_votes", "decisions", "label_answers", "finding_state", "number", "fingerprint"} {
		// Two numbers find the run and the alias, and neither is sent.
		text := strings.NewReplacer("r.number = f.last_run", "", "order by (a.id = f.id) desc, a.number", "").Replace(query)
		if regexp.MustCompile(`\b` + word + `\b`).MatchString(text) {
			t.Errorf("the query of an item names %s:\n%s", word, query)
		}
	}
	if strings.Contains(query, "*") {
		t.Errorf("the query of an item reads every column of a table:\n%s", query)
	}
}

func TestAnItemHoldsWhatAPersonNeedsToAnswer(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept))

	item := e.next(e.tia, "").Item

	for key, want := range map[string]any{
		"profile": "code-review", "category": "logic-error", "claim": claimA, "file": "src/handler.ts", "line": 42.0, "citedRow": 1.0,
		"evidence": " function handle(request) {\n+  return;\n   respond(request);\n }", "commit": strings.Repeat("3", 40),
	} {
		if item[key] != want {
			t.Errorf("%s is %v, want %v", key, item[key], want)
		}
	}
	places, _ := json.Marshal(item["relatedCode"])
	if want := `[{"end":24,"file":"src/respond.ts","kind":"definition","name":"respond","start":10},{"cut":true,"end":40,"file":"src/server.ts","kind":"caller","name":"handle","start":31}]`; string(places) != want {
		t.Errorf("the related code is %s, want %s", places, want)
	}

	if item["link"] != nil {
		t.Errorf("an uploaded run has the link %v, want none", item["link"])
	}
	t.Run("a run of a CI job, whose file is on a forge", func(t *testing.T) {
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec(`update runs set provenance = 'ci', uploaded_by = null, claims = '{"forge": "github", "host": "github.com", "repository": "example/project"}'`)
		})
		link, _ := json.Marshal(e.next(e.tia, "").Item["link"])
		if want := `{"commit":"` + strings.Repeat("3", 40) + `","host":"github.com","repository":"example/project"}`; string(link) != want {
			t.Errorf("the link is %s, want %s", link, want)
		}
	})
	t.Run("a finding of a whole file, under a rule and with no related code", func(t *testing.T) {
		e.upload(found{letter: "b", list: discarded, claim: claimB, edit: func(v map[string]any) {
			v["line"], v["rule"] = 0, "cwe-798"
			delete(v, "relatedCode")
			delete(v, "evidenceRow")
		}})
		e.answer(e.tia, e.occurrenceOf(claimA), "blind", "true")
		item := e.next(e.tia, "").Item
		if item["claim"] != claimB || item["rule"] != "cwe-798" || fmt.Sprint(item["relatedCode"]) != "[]" || item["citedRow"] != nil {
			t.Errorf("the item is %v", item)
		}
	})
}

// occurrenceOf is the last occurrence of the claim.
func (e *env) occurrenceOf(claim string) string {
	e.T.Helper()
	var id uuid.UUID
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&id}, "select o.id from occurrences o join runs r on r.id = o.run_id where o.summary = $1 order by r.number desc limit 1", claim)
	})
	return id.String()
}

func TestTwoPeopleMeetTheSameFindingsInTheSameOrder(t *testing.T) {
	e := newEnv(t)
	var findings []found
	for i, letter := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		findings = append(findings, finding(letter, []string{kept, discarded, unreviewed}[i%3]))
	}
	e.upload(findings...)

	mine, theirs := e.walk(e.tia), e.walk(e.bob)

	if len(mine) != len(findings) || !slices.Equal(mine, theirs) {
		t.Fatalf("one person meets %v, the other %v: want the nine findings, in one order", mine, theirs)
	}
	// Each skips what they answered, and the rest stays in its place.
	e.answer(e.tia, e.occurrenceOf(mine[3]), "blind", "unsure")
	if got, want := e.walk(e.tia), slices.Delete(slices.Clone(mine), 3, 4); !slices.Equal(got, want) {
		t.Errorf("after an answer the person meets %v, want %v", got, want)
	}
	if got := e.walk(e.bob); !slices.Equal(got, theirs) {
		t.Errorf("after another's answer the person meets %v, want %v", got, theirs)
	}
}

// TestTheOrderIsNoneOfTheLists stores 300 findings a list after the other, with the random ids the database gives them, drawn here
// from a seed so that the test says one thing. An order by the number, the time or the level would start with the kept ones alone.
func TestTheOrderIsNoneOfTheLists(t *testing.T) {
	const each, first = 100, 60
	e := newEnv(t)
	e.upload(finding("a", kept))
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a seed, so that the test is one test
	e.AsOwner(func(o platformtest.Owner) {
		for i, list := range []string{kept, discarded, unreviewed} {
			for n := range each {
				var bytes [16]byte
				for b := range bytes {
					bytes[b] = byte(random.UintN(256))
				}
				id, number := uuid.UUID(bytes), 2+i*each+n
				o.Exec(`insert into findings (id, org_id, project_id, number, fingerprint, profile, file, category, first_run, last_run, first_seen_at, last_seen_at)
					select $1, org_id, project_id, $2::int, $3, profile, file, category, 1, 1, now(), now() from findings where number = 1`, id, number, fmt.Sprintf("%016x:1", number))
				o.Exec(`insert into occurrences (org_id, run_id, finding_id, list, position, summary) select org_id, id, $1, $2, $3, $2::text from runs where number = 1`, id, list, number)
			}
		}
	})
	e.answer(e.tia, e.occurrenceOf(claimA), "blind", "true")

	met := map[string]int{}
	at := e.next(e.tia, "")
	if at.Left != 3*each {
		t.Fatalf("%d are left, want %d", at.Left, 3*each)
	}
	for range first {
		met[at.claim()]++
		at = e.next(e.tia, at.finding())
	}

	share := 1.0 / 3
	within := 3 * math.Sqrt(first*share*(1-share))
	for _, list := range []string{kept, discarded, unreviewed} {
		if off := math.Abs(float64(met[list]) - first*share); off > within {
			t.Errorf("the first %d hold %d %s findings, want %.0f within %.1f: the order follows the lists", first, met[list], list, first*share, within)
		}
	}
}

func TestTheQueueLeavesOutWhatItMust(t *testing.T) {
	all := []string{claimA, claimB, claimC}
	for _, tc := range []struct {
		name string
		do   func(e *env)
		want []string
	}{
		{"nothing at first", func(*env) {}, all},
		{"a finding the person judged", func(e *env) {
			e.decide(e.tia, e.numberOf(claimA), `{"axis":"judgement","value":"true"}`)
		}, []string{claimB, claimC}},
		{"one they judged and set back since", func(e *env) {
			e.decide(e.tia, e.numberOf(claimA), `{"axis":"judgement","value":"true"}`)
			var id uuid.UUID
			e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&id}, "select id from decisions") })
			e.decide(e.tia, e.numberOf(claimA), fmt.Sprintf(`{"axis":"judgement","value":"undecided","follows":%q}`, id))
		}, []string{claimB, claimC}},
		{"one they resolved, whose page told them the verdict", func(e *env) {
			e.decide(e.tia, e.numberOf(claimB), `{"axis":"lifecycle","value":"resolved"}`)
		}, []string{claimA, claimC}},
		{"not one another person decided", func(e *env) {
			e.decide(e.bob, e.numberOf(claimA), `{"axis":"judgement","value":"true"}`)
			e.decide(e.bob, e.numberOf(claimB), `{"axis":"lifecycle","value":"resolved"}`)
			e.decide(e.bob, e.numberOf(claimC), `{"axis":"suppression","value":"suppressed"}`)
		}, all},
		{"one they answered", func(e *env) { e.answer(e.tia, e.occurrenceOf(claimC), "blind", "false") }, []string{claimA, claimB}},
		{"an alias", func(e *env) { e.merge(claimB, claimA) }, []string{claimA, claimC}},
		{"one whose alias they answered", func(e *env) {
			e.answer(e.tia, e.occurrenceOf(claimB), "blind", "true")
			e.merge(claimB, claimA)
		}, []string{claimC}},
		{"one whose alias they judged", func(e *env) {
			e.decide(e.tia, e.numberOf(claimB), `{"axis":"judgement","value":"true"}`)
			e.merge(claimB, claimA)
		}, []string{claimC}},
		{"the findings of an archived project", func(e *env) {
			e.AsOwner(func(o platformtest.Owner) {
				o.Exec("update projects set archived_at = now(), archived_by = (select id from principals limit 1)")
			})
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.upload(finding("a", kept), finding("b", discarded), finding("c", unreviewed))
			tc.do(e)
			got := e.walk(e.tia)
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("the person meets %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("a finding whose last run is a public view, which it counts", func(t *testing.T) {
		e := newEnv(t)
		e.uploadPublic()
		if at := e.next(e.tia, ""); at.Item != nil || at.Left != 0 || at.PublicViews != 2 {
			t.Errorf("answered %s, want no item, none left and the two findings of the public view counted", at.raw)
		}
		e.upload(finding("a", kept))
		if at := e.next(e.tia, ""); at.Item == nil || at.claim() != claimA || at.Left != 1 || at.PublicViews != 2 {
			t.Errorf("beside a full result answered %s, want its finding, and the same two counted", at.raw)
		}
	})
	t.Run("the findings of another project", func(t *testing.T) {
		e := newEnv(t)
		e.AddProject("beta")
		e.uploadTo("beta", e.result(nil, finding("a", kept)))
		if at := e.next(e.tia, ""); at.Item != nil || at.Left != 0 {
			t.Errorf("answered %s, want nothing: the finding is another project's", at.raw)
		}
	})
}

func TestAnAliasStandsForTheFindingItWasMergedInto(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept), finding("b", discarded))
	shown := e.occurrenceOf(claimB)
	e.merge(claimB, claimA)

	// The person was reading the alias's claim when another merged it: their answer is about what they read, and is the canonical's.
	if got := e.answer(e.tia, shown, "blind", "true"); got.Number != e.numberOf(claimA) || got.Verdict.List != discarded {
		t.Errorf("the answer is %+v, want finding %d, with the verdict of the claim they read", got, e.numberOf(claimA))
	}
	e.refused(e.tia, e.occurrenceOf(claimA), "blind", "true", http.StatusConflict, "label.answered")
}

func TestARevisionIsKeptWithTheAnswerItRevises(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept), finding("b", discarded))
	alias := e.numberOf(claimB)
	e.answer(e.tia, e.occurrenceOf(claimB), "blind", "true")
	e.merge(claimB, claimA)

	// They revise from the canonical finding, whose claim is another's than the one they answered.
	if got := e.answer(e.tia, e.occurrenceOf(claimA), "revised", "false"); got.Verdict.List != discarded {
		t.Errorf("the revision came back with the verdict of the list %s, want that of the claim they answered", got.Verdict.List)
	}
	var stored string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&stored}, `select string_agg(concat_ws(' ', a.stage, f.number, o.summary), ', ' order by a.stage)
			from label_answers a join findings f on f.id = a.finding_id join occurrences o on o.id = a.occurrence_id`)
	})
	if want := fmt.Sprintf("blind %d %s, revised %d %s", alias, claimB, alias, claimB); stored != want {
		t.Errorf("the platform keeps %q, want %q", stored, want)
	}
}

func TestSkippingComesBackToWhatWasSkipped(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept), finding("b", discarded))
	first := e.next(e.tia, "")
	second := e.next(e.tia, first.finding())
	if first.claim() == second.claim() || first.Left != 2 || second.Left != 2 {
		t.Fatalf("after a skip: %s then %s, want the other finding, and two left", first.raw, second.raw)
	}

	if again := e.next(e.tia, second.finding()); again.claim() != first.claim() {
		t.Errorf("after the last the person meets %v, want the first they skipped", again.Item)
	}
	e.answer(e.tia, first.occurrence(), "blind", "true")
	if only := e.next(e.tia, second.finding()); only.Item == nil || only.claim() != second.claim() || only.Left != 1 || only.Answered != 1 {
		t.Errorf("with one left a skip answers %s, want the same finding again", only.raw)
	}
	e.answer(e.tia, second.occurrence(), "blind", "true")
	if none := e.next(e.tia, second.finding()); none.Item != nil || none.Left != 0 || none.Answered != 2 {
		t.Errorf("with none left the platform answers %s", none.raw)
	}
}

func TestAnAnswerIsGivenOnceAndRevisedOnce(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept))
	shown := e.occurrenceOf(claimA)

	e.refused(e.tia, shown, "revised", "false", http.StatusConflict, "label.blind-first")
	if got := e.answer(e.tia, shown, "blind", "false"); got.Stage != "blind" || got.Answer != "false" {
		t.Errorf("the answer came back as %+v", got)
	}
	e.refused(e.tia, shown, "blind", "true", http.StatusConflict, "label.answered")
	if got := e.answer(e.tia, shown, "revised", "true"); got.Stage != "revised" || got.Answer != "true" {
		t.Errorf("the revised answer came back as %+v", got)
	}
	e.refused(e.tia, shown, "revised", "unsure", http.StatusConflict, "label.answered")

	// The first answer is kept as it was, beside the revised one, with how long it took.
	var stored string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&stored}, "select string_agg(stage || ' ' || answer || ' ' || answer_ms, ', ' order by stage) from label_answers")
	})
	if stored != "blind false 41000, revised true 41000" {
		t.Errorf("the platform keeps %q", stored)
	}
	// They answered one finding, and another person none.
	if one, other := e.next(e.tia, "").Answered, e.next(e.bob, "").Answered; one != 1 || other != 0 {
		t.Errorf("one person answered %d findings and the other %d, want 1 and 0", one, other)
	}
	// Another person's answer is their own.
	e.answer(e.bob, shown, "blind", "true")
}

func TestOfTwoAnswersAtOnceOneIsKept(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept))
	shown := e.occurrenceOf(claimA)

	for _, stage := range []string{"blind", "revised"} {
		codes := make([]int, 8)
		var all sync.WaitGroup
		for i := range codes {
			all.Go(func() { codes[i], _ = e.post(e.tia, shown, stage, []string{"true", "false"}[i%2]) })
		}
		all.Wait()
		slices.Sort(codes)
		if want := []int{201, 409, 409, 409, 409, 409, 409, 409}; !slices.Equal(codes, want) {
			t.Errorf("eight %s answers at once were answered %v, want one kept", stage, codes)
		}
	}
}

func TestTheVerdictComesWithTheAnswer(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept), finding("b", discarded), finding("c", unreviewed))

	for claim, want := range map[string]struct{ list, level, votes string }{
		claimA: {kept, "high", `[{"keep":true,"lens":"real","reasoning":"The early return skips the call."},{"keep":true,"lens":"introduced","reasoning":"The line is new in this change."},{"keep":true,"lens":"consequential","reasoning":"No response is ever sent."}]`},
		claimB: {discarded, "", `[{"keep":true,"lens":"real","reasoning":"It reads so."},{"keep":false,"lens":"introduced","reasoning":"It was there before."},{"keep":false,"lens":"consequential","reasoning":"Nobody calls it."}]`},
		claimC: {unreviewed, "", `[{"error":"the request timed out","failure":{"kind":"timeout"},"keep":false,"lens":"real"},{"error":"the request timed out","failure":{"kind":"timeout"},"keep":false,"lens":"introduced"},{"error":"the request timed out","failure":{"kind":"timeout"},"keep":false,"lens":"consequential"}]`},
	} {
		got := e.answer(e.tia, e.occurrenceOf(claim), "blind", "not-exploitable")
		votes, _ := json.Marshal(got.Verdict.Votes)
		if got.Number != e.numberOf(claim) || got.Verdict.List != want.list || got.Verdict.Level != want.level || string(votes) != want.votes {
			t.Errorf("the answer to %s came back as %+v, want finding %d, %+v", claim, got, e.numberOf(claim), want)
		}
	}
}

// A judgement recorded from the answer names the run whose claim was read and follows the judgement that holds, so the answer says both.
func TestTheAnswerSaysWhatAJudgementFollows(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept), finding("b", kept), finding("c", kept))
	shown := e.occurrenceOf(claimA)
	e.upload(finding("a", kept))
	e.decide(e.bob, e.numberOf(claimA), `{"axis":"judgement","value":"false","reason":"wrong-claim"}`)
	e.decide(e.bob, e.numberOf(claimB), `{"axis":"judgement","value":"not-exploitable","reason":"mitigated"}`)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update decisions set expires_at = now() - interval '1 day' where value = 'not-exploitable'")
	})
	heldBy := func(claim string) string {
		var id uuid.UUID
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&id}, "select d.id from decisions d join findings f on f.id = d.finding_id where f.number = $1", e.numberOf(claim))
		})
		return id.String()
	}

	got := e.answer(e.tia, shown, "blind", "true")
	if got.Run != 1 || got.Judgement["value"] != "false" || got.Judgement["reason"] != "wrong-claim" || got.JudgementDecision != heldBy(claimA) {
		t.Errorf("the answer is %+v, want run 1 and the judgement false that another person made", got)
	}
	got = e.answer(e.tia, e.occurrenceOf(claimB), "blind", "true")
	if got.Judgement["value"] != "undecided" || got.Judgement["expired"] == nil || got.JudgementDecision != heldBy(claimB) {
		t.Errorf("the answer is %+v, want an expired judgement, which the next one follows", got)
	}
	got = e.answer(e.tia, e.occurrenceOf(claimC), "blind", "true")
	if got.Judgement["value"] != "undecided" || got.JudgementDecision != "" {
		t.Errorf("the answer is %+v, want no judgement and none to follow", got)
	}
}

func TestAnAnswerIsOfTheClaimThePersonRead(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept))
	shown := e.next(e.tia, "").occurrence()
	// A run that ends while they read finds the same code, and says something else of it.
	e.upload(found{letter: "a", list: discarded, claim: "Another claim."})

	first := e.answer(e.tia, shown, "blind", "true")
	revised := e.answer(e.tia, shown, "revised", "false")

	if first.Verdict.List != kept || revised.Verdict.List != kept {
		t.Errorf("the verdicts are %q then %q, want the one of the claim they read", first.Verdict.List, revised.Verdict.List)
	}
	var claims string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&claims}, "select string_agg(distinct o.summary, ', ') from label_answers a join occurrences o on o.id = a.occurrence_id")
	})
	if claims != claimA {
		t.Errorf("the answers are kept on %q, want %q", claims, claimA)
	}
}

func TestAnAnswerIsRefused(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept), finding("b", discarded))
	e.AddProject("beta")
	e.uploadTo("beta", e.result(nil, finding("c", kept)))
	e.uploadPublic()
	var public uuid.UUID
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&public}, "select o.id from occurrences o join runs r on r.id = o.run_id where r.view = 'public' limit 1")
	})
	e.decide(e.tia, e.numberOf(claimB), `{"axis":"lifecycle","value":"resolved"}`)

	for name, tc := range map[string]struct {
		occurrence, stage, answer string
		status                    int
		code                      string
	}{
		"nothing the platform holds":         {uuid.NewString(), "blind", "true", http.StatusNotFound, "finding.not-found"},
		"another project's":                  {e.occurrenceOf(claimC), "blind", "true", http.StatusNotFound, "finding.not-found"},
		"a public view's":                    {public.String(), "blind", "true", http.StatusNotFound, "finding.not-found"},
		"one the person decided on":          {e.occurrenceOf(claimB), "blind", "true", http.StatusConflict, "label.seen"},
		"no answer the platform knows":       {e.occurrenceOf(claimA), "blind", "maybe", http.StatusUnprocessableEntity, "request.invalid"},
		"no stage the platform knows":        {e.occurrenceOf(claimA), "seen", "true", http.StatusUnprocessableEntity, "request.invalid"},
		"no id":                              {"1", "blind", "true", http.StatusUnprocessableEntity, "request.invalid"},
		"a revision of what was not blind":   {e.occurrenceOf(claimB), "revised", "true", http.StatusConflict, "label.blind-first"},
		"a revision of another project's":    {e.occurrenceOf(claimC), "revised", "true", http.StatusNotFound, "finding.not-found"},
		"a revision of nothing the platform": {uuid.NewString(), "revised", "true", http.StatusNotFound, "finding.not-found"},
	} {
		t.Run(name, func(t *testing.T) { e.refused(e.tia, tc.occurrence, tc.stage, tc.answer, tc.status, tc.code) })
	}

	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update projects set archived_at = now(), archived_by = (select id from principals limit 1)")
	})
	e.refused(e.tia, e.occurrenceOf(claimA), "blind", "true", http.StatusConflict, "project.archived")
	var kept int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&kept}, "select count(*) from label_answers") })
	if kept != 0 {
		t.Errorf("%d answers were kept, want none", kept)
	}
}

func TestAPersonWhoDecidedAfterTheirAnswerMayStillReviseIt(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept))
	shown := e.occurrenceOf(claimA)
	e.answer(e.tia, shown, "blind", "false")
	e.decide(e.tia, e.numberOf(claimA), `{"axis":"judgement","value":"true"}`)
	e.answer(e.tia, shown, "revised", "true")
}

func TestTheAuditEntryDoesNotSayTheAnswer(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept))
	e.answer(e.tia, e.occurrenceOf(claimA), "blind", "not-exploitable")
	e.answer(e.tia, e.occurrenceOf(claimA), "revised", "unsure")

	var entries string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&entries}, `select string_agg(concat_ws(' ', actor_type, actor_id, object_type, object_id, detail), '; ' order by seq) from audit_entries where action = 'label.answered'`)
	})
	person := "person " + e.tiaPerson.ID.String() + " finding 1 "
	if want := person + `{"stage": "blind", "finding": 1}; ` + person + `{"stage": "revised", "finding": 1}`; entries != want {
		t.Errorf("the trail says %q, want %q", entries, want)
	}
}

func TestNobodyIsShownAnothersAnswer(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept))
	before := e.next(e.bob, "").raw
	page := func() string { return e.Do(http.MethodGet, "/v1/projects/alpha/findings/1", e.bob, "").Body.String() }
	pageBefore := page()

	e.answer(e.tia, e.occurrenceOf(claimA), "blind", "not-exploitable")

	if after := e.next(e.bob, "").raw; after != before {
		t.Errorf("once another answered the queue says %s, and said %s", after, before)
	}
	if after := page(); after != pageBefore {
		t.Errorf("once another answered the finding's page says %s, and said %s", after, pageBefore)
	}
}

// progress is what the platform says of a project's labels to a person.
func (e *env) progress(cookie *http.Cookie) string {
	e.T.Helper()
	rec := e.Do(http.MethodGet, "/v1/projects/alpha/labels", cookie, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the labels were answered %d %q, want 200", rec.Code, rec.Body)
	}
	return strings.TrimSpace(rec.Body.String())
}

// progressed is the answer that holds the counts, as the platform writes it: with the target, the fewest pairs and no kappa.
func progressed(yes, no, blind int, pairs string, disagreements int) string {
	return fmt.Sprintf(`{"true":%d,"false":%d,"blind":%d,"target":{"from":150,"to":170},"pairs":%s,"minPairs":30,"disagreements":%d}`, yes, no, blind, pairs, disagreements)
}

const noPairs = `{"bothTrue":0,"bothFalse":0,"firstTrue":0,"secondTrue":0,"leftOut":0}`

func TestTheLabelsOfAProjectAreCountedFromWhatPeopleSaid(t *testing.T) {
	e := newEnv(t)
	vic, _ := e.SignIn("vic", authz.Viewer)
	e.upload(finding("a", kept), finding("b", discarded), finding("c", unreviewed), finding("d", kept))
	if got, want := e.progress(vic), progressed(0, 0, 0, noPairs, 0); got != want {
		t.Fatalf("a project nobody labelled answers %s, want %s", got, want)
	}

	e.answer(e.tia, e.occurrenceOf(claimA), "blind", "true")
	e.answer(e.bob, e.occurrenceOf(claimA), "blind", "true")
	e.answer(e.tia, e.occurrenceOf(claimB), "blind", "true")
	e.answer(e.bob, e.occurrenceOf(claimB), "blind", "false")
	e.answer(e.tia, e.occurrenceOf(claimC), "blind", "false")
	if got, want := e.progress(vic), progressed(1, 1, 2, `{"bothTrue":1,"bothFalse":0,"firstTrue":1,"secondTrue":0,"leftOut":0}`, 1); got != want {
		t.Errorf("the answers are counted %s, want %s", got, want)
	}

	// A judgement of someone who did not answer is a word, the one that holds alone; one of not exploitable is none.
	number := e.numberOf("The claim about d.")
	e.decide(e.bob, number, `{"axis":"judgement","value":"true"}`)
	if got, want := e.progress(vic), progressed(2, 1, 2, `{"bothTrue":1,"bothFalse":0,"firstTrue":1,"secondTrue":0,"leftOut":0}`, 1); got != want {
		t.Errorf("with a judgement they are counted %s, want %s", got, want)
	}
	var held string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&held}, "select d.id::text from decisions d join findings f on f.id = d.finding_id where f.number = $1 and d.axis = 'judgement'", number)
	})
	// The judgement that follows it is the one that holds, whoever made the first.
	e.decide(e.tia, number, fmt.Sprintf(`{"axis":"judgement","value":"false","reason":"wrong-claim","follows":%q}`, held))
	if got, want := e.progress(vic), progressed(1, 2, 2, `{"bothTrue":1,"bothFalse":0,"firstTrue":1,"secondTrue":0,"leftOut":0}`, 1); got != want {
		t.Errorf("with the judgement changed they are counted %s, want %s", got, want)
	}

	// What a rule or a model decided is nobody's word, and a finding that was resolved keeps its label.
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update decisions set decider_type = 'model', decider_id = null where axis = 'judgement'")
		o.Exec(`insert into decisions (org_id, finding_id, axis, value, decider_type)
			select f.org_id, f.id, 'lifecycle', 'resolved', 'rule' from findings f where f.number = $1`, e.numberOf(claimA))
	})
	if got, want := e.progress(vic), progressed(1, 1, 2, `{"bothTrue":1,"bothFalse":0,"firstTrue":1,"secondTrue":0,"leftOut":0}`, 1); got != want {
		t.Errorf("with a model's judgement and a rule's resolution they are counted %s, want %s", got, want)
	}

	// The answers of an alias count for the finding it was merged into: the two people agree on neither now, and are one pair.
	e.merge(claimB, claimA)
	if got, want := e.progress(vic), progressed(1, 1, 2, `{"bothTrue":1,"bothFalse":0,"firstTrue":0,"secondTrue":0,"leftOut":0}`, 0); got != want {
		t.Errorf("with a finding merged into another they are counted %s, want %s", got, want)
	}
}

func TestTheJudgementOfAnAliasCountsForTheFindingItWasMergedInto(t *testing.T) {
	e := newEnv(t)
	e.upload(finding("a", kept), finding("b", kept))
	e.decide(e.bob, e.numberOf(claimA), `{"axis":"judgement","value":"true"}`)
	e.answer(e.tia, e.occurrenceOf(claimB), "blind", "false")
	if got, want := e.progress(e.tia), progressed(1, 1, 1, noPairs, 0); got != want {
		t.Fatalf("the two findings are counted %s, want %s", got, want)
	}
	e.merge(claimA, claimB)
	if got, want := e.progress(e.tia), progressed(0, 0, 0, noPairs, 1); got != want {
		t.Errorf("with the one merged into the other they are counted %s, want %s", got, want)
	}
}

func TestTheLabelsAreOfTheProjectAlone(t *testing.T) {
	e := newEnv(t)
	e.AddProject("beta")
	e.upload(finding("a", kept))
	// Answered before the other project holds the same claim, by which the finding is looked up.
	e.answer(e.tia, e.occurrenceOf(claimA), "blind", "true")
	e.uploadTo("beta", e.result(nil, finding("a", kept)))

	if rec := e.Do(http.MethodGet, "/v1/projects/beta/labels", e.tia, ""); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != progressed(0, 0, 0, noPairs, 0) {
		t.Errorf("another project's labels are answered %d %s, want none", rec.Code, rec.Body)
	}
	if rec := e.Do(http.MethodGet, "/v1/projects/nothing/labels", e.tia, ""); rec.Code != http.StatusNotFound {
		t.Errorf("the labels of a project that is not there are answered %d, want 404", rec.Code)
	}
}
