package exports_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// The lists of a result.
const (
	kept       = "kept"
	discarded  = "discarded"
	unreviewed = "unreviewed"
)

// The commit the fixture's review ended at.
const head = "3333333333333333333333333333333333333333"

// today is when the platform of a test begins, which a test moves on from.
var today = time.Date(2026, time.December, 23, 9, 0, 0, 0, time.UTC)

// env is a platform with a project of the default branch main, a person who triages it and one who only reads it.
type env struct {
	*platformtest.Platform
	clock     *platformtest.Clock
	alpha     uuid.UUID
	tia, vic  *http.Cookie
	tiaPerson authn.Principal
	results   int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	clock := platformtest.NewClock(today)
	p := platformtest.New(t, platformtest.Options{Clock: clock.Now})
	e := &env{Platform: p, clock: clock, alpha: p.AddProject("alpha")}
	e.AsOwner(func(o platformtest.Owner) { o.Exec("update projects set default_branch = 'main'") })
	e.tia, e.tiaPerson = p.SignIn("tia", authz.Triager)
	e.vic, _ = p.SignIn("vic", authz.Viewer)
	return e
}

// found is a verdict of a result: the finding it is of, by a letter, in the file of that letter.
type found struct {
	letter, list, level string
	edit                func(v map[string]any)
}

// at is a kept finding of a level, and in is one of another list, which has none.
func at(letter, level string) found { return found{letter: letter, list: kept, level: level} }
func in(letter, list string) found  { return found{letter: letter, list: list} }

func (f found) with(edit func(v map[string]any)) found {
	f.edit = edit
	return f
}

func fixture(t *testing.T, name string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", name))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func vote(lens string, keep bool) map[string]any {
	return map[string]any{"angle": lens, "vote": map[string]any{"keep": keep, "reasoning": "What the voter of " + lens + " thought."}, "error": nil, "failure": nil}
}

func failedVote(lens string) map[string]any {
	return map[string]any{"angle": lens, "vote": nil, "error": "the request timed out", "failure": map[string]any{"kind": "timeout"}}
}

// verdict is the fixture's, with the votes that give it its list and its level.
func (f found) verdict(t *testing.T) map[string]any {
	t.Helper()
	v := fixture(t, "minimal.json")["kept"].([]any)[0].(map[string]any)
	v["fingerprint"] = strings.Repeat(fmt.Sprintf("%02x", f.letter[0]), 8) + ":1"
	v["file"] = "src/" + f.letter + ".ts"
	v["summary"] = "The claim about " + f.letter + "."
	delete(v, "confidence")
	votes := map[string][]any{
		"high":     {vote("real", true), vote("introduced", true), vote("consequential", true)},
		"medium":   {vote("real", true), vote("introduced", true), vote("consequential", false)},
		"low":      {vote("real", true), vote("introduced", false), vote("consequential", false)},
		discarded:  {vote("real", false), vote("introduced", false), vote("consequential", false)},
		unreviewed: {vote("real", false), failedVote("introduced"), failedVote("consequential")},
	}
	held := f.list
	if f.level != "" {
		held, v["confidence"] = f.level, f.level
	}
	v["votes"], v["keptVotes"] = votes[held], map[string]int{"high": 3, "medium": 2, "low": 1}[held]
	if f.edit != nil {
		f.edit(v)
	}
	return v
}

// failOn is the edit of a result whose profile fails a run at a level.
func failOn(level string) func(doc map[string]any) {
	return func(doc map[string]any) {
		profile := doc["meta"].(map[string]any)["profiles"].(map[string]any)["code-review"].(map[string]any)
		profile["failOn"], profile["gating"] = level, level != "none"
	}
}

// result is a result that holds the findings, unlike any before it.
func (e *env) result(edit func(doc map[string]any), findings ...found) string {
	e.T.Helper()
	t := e.T.(*testing.T)
	e.results++
	doc := fixture(t, "minimal.json")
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
	return marshal(t, doc)
}

func marshal(t *testing.T, doc any) string {
	t.Helper()
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// upload sends a result whose profile fails a run at high, and send one that is written already.
func (e *env) upload(findings ...found) {
	e.T.Helper()
	e.send(e.result(failOn("high"), findings...))
}

func (e *env) send(body string) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/runs", e.tia, body); rec.Code != http.StatusCreated {
		e.T.Fatalf("the upload answered %d %q, want 201", rec.Code, rec.Body)
	}
}

// fromCI makes a run one a job submitted, on a branch and by an event.
func (e *env) fromCI(run int, branch, event string) {
	e.T.Helper()
	claims := fmt.Sprintf(`{"forge":"github","host":"github.com","repository":"example/project","repositoryId":74,"ref":"refs/heads/%s","event":%q}`, branch, event)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update runs set provenance = 'ci', uploaded_by = null, claims = $1::jsonb where number = $2", claims, run)
	})
}

// numberOf is the number the project gave the finding of a letter.
func (e *env) numberOf(letter string) int {
	e.T.Helper()
	var number int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&number}, "select number from findings where file = $1", "src/"+letter+".ts")
	})
	return number
}

func (e *env) decide(letter, decision string) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", e.numberOf(letter)), e.tia, decision); rec.Code != http.StatusCreated {
		e.T.Fatalf("the decision answered %d %q, want 201", rec.Code, rec.Body)
	}
}

// merge makes the finding of one letter an alias of the finding of another, as a confirm does.
func (e *env) merge(alias, canonical string) {
	e.T.Helper()
	from, into := e.numberOf(alias), e.numberOf(canonical)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update findings set merged_into = (select id from findings where number = $1), merged_at = now() where number = $2", into, from)
	})
}

// count is the one number a query of the owner finds.
func (e *env) count(query string, args ...any) int {
	e.T.Helper()
	var n int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, query, args...) })
	return n
}

func (e *env) get(cookie *http.Cookie, query string) *httptest.ResponseRecorder {
	return e.Do(http.MethodGet, "/v1/projects/alpha/exports/sarif"+query, cookie, "")
}

func sha256Of(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// fixtureReport is a scanner's report as a result says it was read.
func fixtureReport() map[string]any {
	return map[string]any{"format": "sarif", "profile": "code-review", "scanner": "Semgrep @oss", "status": "read", "problems": []any{}}
}
