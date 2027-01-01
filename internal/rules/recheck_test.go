package rules_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/identity"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/rules"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The fingerprints of the findings the tests make. Each is in the function handleUpload of src/handler.ts, and each of its
// verdicts cites the row "+  return;".
const (
	first  = "1111111111111111:1"
	second = "2222222222222222:1"
	third  = "3333333333333333:1"
)

const (
	handleUpload = "handleUpload"
	theFile      = "src/handler.ts"
	// theRow is the row the fixture's verdict cites.
	theRow = "+  return;"
)

// env is a platform with a project, a person who uploads and decides, and one who only reads.
type env struct {
	*platformtest.Platform
	triager, viewer *http.Cookie
	person          authn.Principal
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvOf(t, platformtest.Options{})
}

func newEnvOf(t *testing.T, opts platformtest.Options) *env {
	t.Helper()
	p := platformtest.New(t, opts)
	p.AddProject("alpha")
	e := &env{Platform: p}
	e.triager, e.person = p.SignIn("tia", authz.Triager)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	return e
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

// verdict is minimal.json's kept verdict with the fingerprint, in the function handleUpload, and the edits.
func verdict(t *testing.T, fingerprint string, edits ...func(v map[string]any)) map[string]any {
	t.Helper()
	v := fixture(t)["kept"].([]any)[0].(map[string]any)
	v["fingerprint"] = fingerprint
	v["function"] = handleUpload
	for _, edit := range edits {
		edit(v)
	}
	return v
}

// citing is an edit of a verdict that has it cite the row, between two rows of context that are the same whatever the row is.
func citing(row string) func(v map[string]any) {
	return func(v map[string]any) {
		v["evidence"] = " function handleUpload(request) {\n" + row + "\n   respond(request);\n }"
		v["evidenceRow"] = 1.0
	}
}

// inContext is an edit of a verdict that changes the rows around the one it cites, and not that one.
func inContext(v map[string]any) {
	v["evidence"] = " function handleUpload(req, res) {\n" + theRow + "\n   respond(req, res);\n }"
	v["evidenceRow"] = 1.0
}

// result is the n-th result of the project: minimal.json, a review of the range, with the verdicts as its kept findings and
// the edits, and its own duration, so that no result is the duplicate of another.
func result(t *testing.T, n int, edits []func(d map[string]any), verdicts ...map[string]any) []byte {
	t.Helper()
	doc := fixture(t)
	kept := make([]any, len(verdicts))
	for i, v := range verdicts {
		kept[i] = v
	}
	doc["kept"] = kept
	doc["meta"].(map[string]any)["durationMs"] = float64(n)
	for _, edit := range edits {
		edit(doc)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// listing is an edit of a result that has the code-review profile list the files, and no other, as what it reviewed.
func listing(files ...string) func(d map[string]any) {
	return func(d map[string]any) {
		review := d["meta"].(map[string]any)["profiles"].(map[string]any)["code-review"].(map[string]any)
		coverage := make([]any, len(files))
		for i, file := range files {
			coverage[i] = map[string]any{"file": file, "status": "reviewed"}
		}
		review["coverage"] = coverage
	}
}

// ofPaths is an edit of a result that makes it a review of the paths it lists, which is no review of a range of changes.
func ofPaths(d map[string]any) {
	d["meta"].(map[string]any)["source"] = map[string]any{
		"kind": "paths", "commit": "3333333333333333333333333333333333333333", "paths": []any{"src"}, "skips": false, "objectFormat": "sha1",
	}
}

func (e *env) upload(body []byte) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/runs", e.triager, string(body)); rec.Code != http.StatusCreated {
		e.T.Fatalf("the upload answered %d %q, want 201", rec.Code, rec.Body)
	}
}

// decision is a decision as the page of a finding lists it.
type decision struct {
	ID          uuid.UUID `json:"id"`
	Axis        string    `json:"axis"`
	Value       string    `json:"value"`
	Recheck     string    `json:"recheck"`
	DeciderType string    `json:"deciderType"`
	Run         int       `json:"run"`
	Supersedes  *uuid.UUID
	Decider     struct{ Name string }
}

// suppress suppresses a finding as the triager does, as it was seen in the last run, and returns the decision.
func (e *env) suppress(finding int, recheck string) decision {
	e.T.Helper()
	body := `{"axis":"suppression","value":"suppressed"}`
	if recheck != "" {
		body = fmt.Sprintf(`{"axis":"suppression","value":"suppressed","recheck":%q}`, recheck)
	}
	rec := e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", finding), e.triager, body)
	if rec.Code != http.StatusCreated {
		e.T.Fatalf("suppressing finding %d answered %d %q, want 201", finding, rec.Code, rec.Body)
	}
	var made decision
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
		e.T.Fatal(err)
	}
	return made
}

// page is what a finding's page says of its suppression and its decisions.
type page struct {
	Suppression struct {
		Value   string
		Expired *struct{}
	}
	Decisions []decision
}

func (e *env) pageOf(finding int) page {
	e.T.Helper()
	rec := e.Do(http.MethodGet, fmt.Sprintf("/v1/projects/alpha/findings/%d", finding), e.viewer, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the page of finding %d answered %d %q", finding, rec.Code, rec.Body)
	}
	var out page
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.T.Fatal(err)
	}
	return out
}

// suppressionDecisions are the decisions of a finding's suppression chain, the oldest first.
func (e *env) suppressionDecisions(finding int) []decision {
	e.T.Helper()
	var out []decision
	for _, d := range slices.Backward(e.pageOf(finding).Decisions) {
		if d.Axis == "suppression" {
			out = append(out, d)
		}
	}
	return out
}

// listed is the numbers the queue lists for a filter, the lowest first.
func (e *env) listed(q string) []int {
	e.T.Helper()
	rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings?limit=200&q="+q, e.viewer, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the queue at %q answered %d %q", q, rec.Code, rec.Body)
	}
	var queue struct{ Rows []struct{ Number int } }
	if err := json.Unmarshal(rec.Body.Bytes(), &queue); err != nil {
		e.T.Fatal(err)
	}
	numbers := make([]int, len(queue.Rows))
	for i, row := range queue.Rows {
		numbers[i] = row.Number
	}
	slices.Sort(numbers)
	return numbers
}

// requireSuppressed holds the findings the queue lists with suppression:suppressed to be those of the numbers.
func (e *env) requireSuppressed(want ...int) {
	e.T.Helper()
	if got := e.listed("status:all+judgement:all+suppression:suppressed"); !slices.Equal(got, want) {
		e.T.Errorf("the suppressed findings are %v, want %v", got, want)
	}
}

func TestTheRowRecheckLiftsTheSuppressionWhenTheRowChanges(t *testing.T) {
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, second)))
	e.upload(result(t, 2, nil, verdict(t, first), verdict(t, second)))
	held := e.suppress(1, "row")
	e.suppress(2, "row")
	e.requireSuppressed(1, 2)

	// Run 3 finds the first finding on another row, and the second on the row it had.
	e.upload(result(t, 3, nil, verdict(t, first, citing("+  return null;")), verdict(t, second)))

	chain := e.suppressionDecisions(1)
	if len(chain) != 2 {
		t.Fatalf("finding 1 holds %d suppression decisions, want the person's and the rule's", len(chain))
	}
	lift := chain[1]
	if lift.Value != "none" || lift.DeciderType != "rule" || lift.Run != 3 || lift.Recheck != "row" ||
		lift.Supersedes == nil || *lift.Supersedes != held.ID || lift.Decider.Name != "" {
		t.Errorf("the rule's decision is %+v, want a none of a rule that follows the suppression, for the row's re-check, naming run 3", lift)
	}
	if page := e.pageOf(1); page.Suppression.Value != "none" || page.Suppression.Expired != nil {
		t.Errorf("the page of finding 1 says its suppression is %+v, want none, and not expired", page.Suppression)
	}
	if got := e.listed("status:open+judgement:undecided"); !slices.Equal(got, []int{1}) {
		t.Errorf("the queue lists %v, want finding 1 alone, back in it; finding 2's row is the same", got)
	}
	e.requireSuppressed(2)

	var byRule, byPerson int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&byRule}, "select count(*)::int from decisions where decider_type = 'rule' and decider_id is null")
		o.Scan([]any{&byPerson}, "select count(*)::int from decisions where decider_type = 'person' and decider_id is not null")
	})
	if byRule != 1 || byPerson != 2 {
		t.Errorf("the database holds %d decisions of a rule that name no person and %d of a person, want 1 and the 2 suppressions", byRule, byPerson)
	}
	sum := sha256.Sum256([]byte(theRow))
	for _, tc := range []struct {
		name string
		id   any
		want map[string]any
	}{
		{"the person's suppression", held.ID, map[string]any{"recheck": "row", "row": hex.EncodeToString(sum[:])}},
		{"the rule's lifting", lift.ID, map[string]any{"recheck": "row", "run": 3.0}},
	} {
		var raw string
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&raw}, "select trigger::text from decisions where id = $1", tc.id)
		})
		var got map[string]any
		if err := json.Unmarshal([]byte(raw), &got); err != nil || !maps.Equal(got, tc.want) {
			t.Errorf("%s keeps the trigger %s (%v), want %v", tc.name, raw, err, tc.want)
		}
	}
	if n := len(e.suppressionDecisions(2)); n != 1 {
		t.Errorf("finding 2 holds %d suppression decisions, want the person's alone", n)
	}
}

func TestTheRowRecheckHoldsWhenTheRowIsTheSame(t *testing.T) {
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first)))
	e.suppress(1, "row")

	for i, tc := range []struct {
		name  string
		edits func(v map[string]any)
	}{
		{"the same verdict again", func(v map[string]any) {}},
		{"the rows around it changed", inContext},
		{"trailing white space after it", citing(theRow + "  \t")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.upload(result(t, i+2, nil, verdict(t, first, tc.edits)))

			if n := len(e.suppressionDecisions(1)); n != 1 {
				t.Errorf("finding 1 holds %d suppression decisions after %s, want the person's alone", n, tc.name)
			}
			e.requireSuppressed(1)
		})
	}
}

func TestTheRowRecheckHoldsForAFindingTheRunDidNotFind(t *testing.T) {
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, second)))
	e.suppress(1, "row")

	e.upload(result(t, 2, nil, verdict(t, second, citing("+  return null;"))))

	if n := len(e.suppressionDecisions(1)); n != 1 {
		t.Errorf("finding 1 holds %d suppression decisions, want the person's alone: run 2 found no row of it", n)
	}
	e.requireSuppressed(1)
}

func TestTheFileRecheckLiftsItWhenARangeReviewListsTheFile(t *testing.T) {
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, second)))
	held := e.suppress(1, "file")
	e.suppress(2, "file")

	t.Run("a range review of another file holds it", func(t *testing.T) {
		e.upload(result(t, 2, []func(d map[string]any){listing("src/other.ts")}))

		e.requireSuppressed(1, 2)
	})

	t.Run("a range review that lists the file lifts it, whether or not it found the finding", func(t *testing.T) {
		e.upload(result(t, 3, []func(d map[string]any){listing(theFile, "src/other.ts")}))

		for _, finding := range []int{1, 2} {
			chain := e.suppressionDecisions(finding)
			if len(chain) != 2 || chain[1].Value != "none" || chain[1].DeciderType != "rule" || chain[1].Run != 3 || chain[1].Recheck != "file" {
				t.Errorf("finding %d holds %+v, want its suppression and a none of a rule, for the file's re-check, naming run 3", finding, chain)
			}
		}
		if chain := e.suppressionDecisions(1); chain[1].Supersedes == nil || *chain[1].Supersedes != held.ID {
			t.Errorf("the rule's decision follows %v, want the suppression %v", chain[1].Supersedes, held.ID)
		}
		e.requireSuppressed()
	})
}

func TestTheFileRecheckOfAProfileReadsThatProfilesCoverage(t *testing.T) {
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first)))
	e.suppress(1, "file")

	// Another profile lists the file, and the finding's own profile does not.
	e.upload(result(t, 2, []func(d map[string]any){
		listing("src/other.ts"),
		func(d map[string]any) {
			profiles := d["meta"].(map[string]any)["profiles"].(map[string]any)
			var copied map[string]any
			if err := json.Unmarshal(mustMarshal(t, profiles["code-review"]), &copied); err != nil {
				t.Fatal(err)
			}
			copied["coverage"] = []any{map[string]any{"file": theFile, "status": "reviewed"}}
			profiles["security"] = copied
		},
	}))

	e.requireSuppressed(1)
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAPathReviewFiresNoFileRecheck(t *testing.T) {
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first)))
	e.suppress(1, "file")

	e.upload(result(t, 2, []func(d map[string]any){ofPaths, listing(theFile)}, verdict(t, first)))

	if n := len(e.suppressionDecisions(1)); n != 1 {
		t.Errorf("finding 1 holds %d suppression decisions after a review of paths that lists its file, want the person's alone", n)
	}
	e.requireSuppressed(1)

	// The same listing in a review of the range is what lifts it.
	e.upload(result(t, 3, []func(d map[string]any){listing(theFile)}, verdict(t, first)))

	e.requireSuppressed()
}

func TestTheRowRecheckReadsTheRowOfAReviewOfPathsToo(t *testing.T) {
	// A row re-check reads the row, whatever the review is of: only the file's re-check is of a range of changes.
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first)))
	e.suppress(1, "row")

	e.upload(result(t, 2, []func(d map[string]any){ofPaths}, verdict(t, first, citing("+  return null;"))))

	e.requireSuppressed()
	if chain := e.suppressionDecisions(1); len(chain) != 2 || chain[1].Run != 2 {
		t.Errorf("finding 1 holds %+v, want the suppression and a rule's none naming run 2", chain)
	}
}

func TestADateAloneAnExpiredAndALiftedSuppressionAreLeftAlone(t *testing.T) {
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, second), verdict(t, third)))
	e.suppress(1, "")
	e.suppress(2, "row")
	lifted := e.suppress(3, "row")
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update decisions set expires_at = now() - interval '1 hour' where finding_id = (select id from findings where number = 2)")
	})
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/findings/3/decisions", e.triager,
		fmt.Sprintf(`{"axis":"suppression","value":"none","follows":%q}`, lifted.ID)); rec.Code != http.StatusCreated {
		t.Fatalf("lifting finding 3 answered %d %q", rec.Code, rec.Body)
	}

	// Run 2 changes the row of each finding and lists the file.
	e.upload(result(t, 2, nil,
		verdict(t, first, citing("+  return null;")), verdict(t, second, citing("+  return null;")), verdict(t, third, citing("+  return null;"))))

	for finding, want := range map[int]int{1: 1, 2: 1, 3: 2} {
		if n := len(e.suppressionDecisions(finding)); n != want {
			t.Errorf("finding %d holds %d suppression decisions, want %d: a date alone, an expired suppression and a lifted one fire no re-check", finding, n, want)
		}
	}
	for _, d := range e.pageOf(3).Decisions {
		if d.DeciderType == "rule" {
			t.Errorf("finding 3 holds a decision of a rule: %+v", d)
		}
	}
	e.requireSuppressed(1)
}

func TestARuleLiftsATriagerFindingOfAnAliasThroughTheAliasesOccurrence(t *testing.T) {
	e := newEnv(t)
	other := func(v map[string]any) { v["function"] = "other" }
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, second, other)))
	e.suppress(1, "row")
	e.suppress(2, "row")
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set merged_into = (select id from findings where number = 1), merged_at = now() where number = 2`)
	})

	// Run 2 finds the alias's fingerprint on another row: the canonical's occurrence of the run is the alias's.
	e.upload(result(t, 2, nil, verdict(t, second, other, citing("+  return null;"))))

	chain := e.suppressionDecisions(1)
	if len(chain) != 2 || chain[1].DeciderType != "rule" || chain[1].Run != 2 || chain[1].Value != "none" {
		t.Errorf("the canonical finding holds %+v, want its suppression and a none of a rule naming run 2", chain)
	}
	if n := len(e.suppressionDecisions(2)); n != 1 {
		t.Errorf("the alias holds %d suppression decisions, want the one it had: a rule writes no decision on an alias", n)
	}
	var onAliases int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&onAliases}, `select count(*) from decisions d join findings f on f.id = d.finding_id
			where d.decider_type = 'rule' and f.merged_into is not null`)
	})
	if onAliases != 0 {
		t.Errorf("%d decisions of a rule are on an alias, want none", onAliases)
	}
}

func TestARuleWritesNoDecisionOnAnAliasWhoseOwnRowChanged(t *testing.T) {
	e := newEnv(t)
	other := func(v map[string]any) { v["function"] = "other" }
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, second, other)))
	e.suppress(2, "file")
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set merged_into = (select id from findings where number = 1), merged_at = now() where number = 2`)
	})

	e.upload(result(t, 2, nil, verdict(t, first), verdict(t, second, other)))

	if n := len(e.suppressionDecisions(2)); n != 1 {
		t.Errorf("the alias holds %d suppression decisions after a range review listing its file, want the one it had", n)
	}
	if n := len(e.suppressionDecisions(1)); n != 0 {
		t.Errorf("the canonical finding holds %d suppression decisions, want none: nobody suppressed it", n)
	}
}

func TestTheRulesReadAResultStoredUnreadAsAnotherIs(t *testing.T) {
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first)))
	e.suppress(1, "row")
	// Run 2 is of a release the platform does not hold yet, so it is kept and not read.
	body := result(t, 2, []func(d map[string]any){func(d map[string]any) { d["meta"].(map[string]any)["version"] = "9.0.0" }},
		verdict(t, first, citing("+  return null;")))
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/runs", e.triager, string(body)); rec.Code != http.StatusAccepted {
		t.Fatalf("run 2 answered %d %q, want 202", rec.Code, rec.Body)
	}
	e.requireSuppressed(1)

	deps := ingest.Deps{
		Store: e.Store, Contracts: platformtest.ContractsHolding(t, "9.0.0"), Limit: 1 << 20,
		AfterRead: []ingest.AfterRead{identity.Propose, rules.Recheck},
	}
	if err := ingest.ReadPending(context.Background(), deps); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	if chain := e.suppressionDecisions(1); len(chain) != 2 || chain[1].DeciderType != "rule" || chain[1].Run != 2 {
		t.Errorf("finding 1 holds %+v after the read, want its suppression and a none of a rule naming run 2", chain)
	}
}

func TestARuleSkipsAFindingAPersonDecidesAtTheSameTime(t *testing.T) {
	e := newEnv(t)
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, second)))
	held := e.suppress(1, "row")
	e.suppress(2, "row")
	body := result(t, 2, nil, verdict(t, first, citing("+  return null;")), verdict(t, second, citing("+  return null;")))

	// A person lifts the first finding's suppression: their decision is written and not yet committed, so that the read of run 2,
	// which sees the suppression as the head of its chain, waits to write the rule's decision after the same one.
	ctx := context.Background()
	tx, err := e.DB.Connect(t, e.DB.AppConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", e.Store.Org().String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id, supersedes, created_at)
		select app_org(), finding_id, 'suppression', 'none', 'person', $2::uuid, id, now() + interval '1 second' from decisions where id = $1`,
		held.ID, e.person.ID); err != nil {
		t.Fatalf("the person's decision: %v", err)
	}
	upload := make(chan int, 1)
	go func() { upload <- e.Do(http.MethodPost, "/v1/projects/alpha/runs", e.triager, string(body)).Code }()
	super := e.DB.Super(t)
	platformtest.WaitFor(t, func() bool {
		var waiting int
		if err := super.QueryRow(ctx, "select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and query like '%insert into decisions%'",
			e.DB.Name).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		return waiting == 1
	})
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if code := <-upload; code != http.StatusCreated {
		t.Fatalf("the upload answered %d, want 201: a person's decision at the same time skips the finding, and fails nothing", code)
	}
	chain := e.suppressionDecisions(1)
	if len(chain) != 2 || chain[1].DeciderType != "person" {
		t.Errorf("finding 1 holds %+v, want its suppression and the person's lifting alone, the rule having skipped it", chain)
	}
	if chain := e.suppressionDecisions(2); len(chain) != 2 || chain[1].DeciderType != "rule" {
		t.Errorf("finding 2 holds %+v, want the rule to have lifted it: only the finding a person decided is skipped", chain)
	}
}

// reviewedAndSuppressed is a project whose two runs of CI both hold the same findings, each in a file of its own that the
// second reviewed, and every other one suppressed by a person with a re-check of the row or of the file.
func reviewedAndSuppressed(t *testing.T, tx pgx.Tx, findings int, recheck string) (project, second uuid.UUID) {
	t.Helper()
	project, second = dbtest.Reviewed(t, tx, dbtest.Findings{Both: findings})
	if _, err := tx.Exec(context.Background(), `insert into run_files (org_id, run_id, profile, path, status)
		select app_org(), $1, profile, file, 'reviewed' from findings`, second); err != nil {
		t.Fatalf("listing the files the run reviewed: %v", err)
	}
	if _, err := tx.Exec(context.Background(), `insert into decisions (org_id, finding_id, axis, value, decider_type, trigger, evidence)
		select app_org(), id, 'suppression', 'suppressed', 'person', jsonb_build_object('recheck', $1::text, 'row', ''), '{"run": 1}'
		from findings where number % 2 = 0`, recheck); err != nil {
		t.Fatalf("suppressing every other finding: %v", err)
	}
	return project, second
}

// rechecks are the two re-checks of a run's suppressions, each returning how many suppressions it reads. Each is tried at a size
// where a query left to the planner is seen to read in the square of it, which by file takes thousands of findings.
var rechecks = []struct {
	name, recheck string
	findings      int
	read          func(q *db.Queries, project, run uuid.UUID) (int, error)
}{
	{name: "by row", recheck: "row", findings: 2000, read: func(q *db.Queries, _, run uuid.UUID) (int, error) {
		held, err := q.RecheckByRow(context.Background(), db.RecheckByRowParams{RunID: run, Number: 2})
		return len(held), err
	}},
	{name: "by file", recheck: "file", findings: 8000, read: func(q *db.Queries, project, run uuid.UUID) (int, error) {
		held, err := q.RecheckByFile(context.Background(), db.RecheckByFileParams{ProjectID: project, RunID: run, Number: 2})
		return len(held), err
	}},
}

// The re-check runs in the transaction that wrote the run's rows, which no statistics count: a query the planner may shape as it
// likes reads every finding of the run, or every file it lists, once for each finding.
func TestTheRecheckReadsEachFindingOfARunOnce(t *testing.T) {
	for _, tc := range rechecks {
		t.Run(tc.name, func(t *testing.T) {
			tx := dbtest.New(t).Unanalyzed(t)
			project, second := reviewedAndSuppressed(t, tx, tc.findings, tc.recheck)

			var held int
			visited := dbtest.Visited(t, tx, func(q *db.Queries) (err error) {
				held, err = tc.read(q, project, second)
				return err
			})

			if held != tc.findings/2 {
				t.Errorf("the re-check read %d suppressions, want the %d of the findings the run holds", held, tc.findings/2)
			}
			if read := visited["findings"] + visited["run_files"] + visited[dbtest.JoinFilter]; read > 4*tc.findings {
				t.Errorf("the re-check read %d rows and pairs for a run of %d findings, want at most four each", read, tc.findings)
			}
		})
	}
}

// Statistics gathered when the decisions were few say nothing of the many there are now, and the re-check must not read them all
// for each finding of the run because it believed them.
func TestTheRecheckReadsTheDecisionsOfEachFindingWhateverTheStatisticsSay(t *testing.T) {
	const findings = 2000
	for _, tc := range rechecks {
		t.Run(tc.name, func(t *testing.T) {
			d := dbtest.New(t)
			d.Misstate(t, "decisions", 1, 100_000)
			tx := d.Unanalyzed(t)
			project, second := reviewedAndSuppressed(t, tx, findings, tc.recheck)

			visited := dbtest.Visited(t, tx, func(q *db.Queries) error {
				_, err := tc.read(q, project, second)
				return err
			})

			if visited["decisions"] > 4*findings {
				t.Errorf("the re-check read %d rows of decisions for a run of %d findings, want at most four each", visited["decisions"], findings)
			}
		})
	}
}
