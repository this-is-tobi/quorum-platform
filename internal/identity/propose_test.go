package identity_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/identity"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The fingerprints of the findings the tests make: one finding each, whatever the code it cites.
const (
	first  = "1111111111111111:1"
	second = "2222222222222222:1"
	third  = "3333333333333333:1"
	other  = "9999999999999999:1"
)

// handleUpload is the function the findings of a test are in: the coarse key's last part.
const handleUpload = "handleUpload"

// env is a platform with a project, and a person who uploads to it.
type env struct {
	*platformtest.Platform
	triager *http.Cookie
	person  authn.Principal
}

func newEnv(t *testing.T, opts platformtest.Options) *env {
	t.Helper()
	p := platformtest.New(t, opts)
	p.AddProject("alpha")
	e := &env{Platform: p}
	e.triager, e.person = p.SignIn("tia", authz.Triager)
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

// verdict is minimal.json's kept verdict, in the function handleUpload, with the fingerprint and the edits.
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

func inFunction(name string) func(v map[string]any) {
	return func(v map[string]any) { v["function"] = name }
}

func withNoFunction(v map[string]any) { delete(v, "function") }

func inCategory(name string) func(v map[string]any) {
	return func(v map[string]any) { v["category"] = name }
}

// result is the n-th result of the project: minimal.json with the verdicts as its kept findings, and its own
// duration, so that no result is the duplicate of another.
func result(t *testing.T, n int, edit func(d map[string]any), verdicts ...map[string]any) []byte {
	t.Helper()
	doc := fixture(t)
	kept := make([]any, len(verdicts))
	for i, v := range verdicts {
		kept[i] = v
	}
	doc["kept"] = kept
	doc["meta"].(map[string]any)["durationMs"] = float64(n)
	if edit != nil {
		edit(doc)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// upload sends the result as the person does, and fails the test unless the run is read.
func (e *env) upload(body []byte) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/runs", e.triager, string(body)); rec.Code != http.StatusCreated {
		e.T.Fatalf("the upload answered %d %q, want 201", rec.Code, rec.Body)
	}
}

// proposal is a row of match_proposals as the numbers of the findings and of the run say it.
type proposal struct {
	Finding, Candidate int
	State              string
	Run                int
}

// proposals are the project's, by the number of the finding each is about.
func (e *env) proposals() []proposal {
	e.T.Helper()
	var raw string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&raw}, `select coalesce(json_agg(json_build_object('Finding', f.number, 'Candidate', c.number, 'State', p.state, 'Run', r.number)
				order by f.number, c.number)::text, '[]')
			from match_proposals p join findings f on f.id = p.finding_id join findings c on c.id = p.candidate_id join runs r on r.id = p.run_id`)
	})
	var found []proposal
	if err := json.Unmarshal([]byte(raw), &found); err != nil {
		e.T.Fatal(err)
	}
	return found
}

func (e *env) requireProposals(want ...proposal) {
	e.T.Helper()
	if got := e.proposals(); !slices.Equal(got, want) {
		e.T.Errorf("the project holds the proposals %+v, want %+v", got, want)
	}
}

func (e *env) requireFindings(want int) {
	e.T.Helper()
	var n int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, "select count(*) from findings") })
	if n != want {
		e.T.Fatalf("the project holds %d findings, want %d", n, want)
	}
}

func TestAnEditedRowIsProposedAsTheSameFinding(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(result(t, 1, nil, verdict(t, first)))
	e.requireProposals()

	// The row the finding cites was edited: its fingerprint is another, and its profile, file, category and function are the same.
	e.upload(result(t, 2, nil, verdict(t, second)))

	e.requireFindings(2)
	e.requireProposals(proposal{Finding: 2, Candidate: 1, State: "pending", Run: 2})
	var waiting int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&waiting}, "select count(*) from match_proposals where state = 'pending' and decided_by is null and decided_at is null and decision_ms is null")
	})
	if waiting != 1 {
		t.Errorf("%d proposals wait for a person, want the one", waiting)
	}
}

func TestAFindingWithNoFunctionIsNeverProposed(t *testing.T) {
	for _, tc := range []struct {
		name string
		// opts and doc make a release whose schema allows what the finding is written with: the vendored ones hold a function to
		// 3 to 64 characters, so an empty one is read from a release that does not.
		opts    platformtest.Options
		doc     func(d map[string]any)
		verdict func(v map[string]any)
	}{
		{"a finding that names none", platformtest.Options{}, nil, withNoFunction},
		{"a finding whose function is empty", platformtest.Options{Contracts: unboundedFunctions(t)}, asLater, inFunction("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, tc.opts)
			// The older finding has a function and the newer has none: profile, file and category alone match any two
			// findings of a file, and are no key.
			e.upload(result(t, 1, tc.doc, verdict(t, first)))
			e.upload(result(t, 2, tc.doc, verdict(t, second, tc.verdict)))

			e.requireFindings(2)
			e.requireProposals()
		})
	}

	t.Run("two findings that name none", func(t *testing.T) {
		e := newEnv(t, platformtest.Options{})
		e.upload(result(t, 1, nil, verdict(t, first, withNoFunction)))
		e.upload(result(t, 2, nil, verdict(t, second, withNoFunction)))

		e.requireFindings(2)
		e.requireProposals()
	})

	t.Run("two findings whose function is empty", func(t *testing.T) {
		e := newEnv(t, platformtest.Options{Contracts: unboundedFunctions(t)})
		e.upload(result(t, 1, asLater, verdict(t, first, inFunction(""))))
		e.upload(result(t, 2, asLater, verdict(t, second, inFunction(""))))

		e.requireFindings(2)
		e.requireProposals()
	})
}

// unboundedFunctions is the platform's releases and a later one, 1.0.0, whose schema holds a function to no pattern: the
// vendored releases hold it to 3 to 64 characters, and a release that does not could be written, whose results the platform
// reads as it reads the others.
func unboundedFunctions(t *testing.T) *contracts.Contracts {
	t.Helper()
	return platformtest.ContractsWithSchema(t, "1.0.0", func(schema map[string]any) {
		for _, list := range []string{"kept", "discarded", "unreviewed"} {
			function := schema["properties"].(map[string]any)[list].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)["function"].(map[string]any)
			delete(function, "pattern")
		}
	})
}

// asLater is an edit of a result that makes it one of the release unboundedFunctions adds.
func asLater(d map[string]any) { d["meta"].(map[string]any)["version"] = "1.0.0" }

func TestAFindingTheRunAlsoFoundIsNoCandidate(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(result(t, 1, nil, verdict(t, first)))

	// Run 2 holds both: the older finding is still there, so the newer is no edit of it.
	e.upload(result(t, 2, nil, verdict(t, first), verdict(t, second)))

	e.requireFindings(2)
	e.requireProposals()
}

func TestTheMostRecentlySeenCandidateIsProposed(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// Run 1 finds two findings of one key, which are no edit of each other, and run 2 finds the first again: the first was seen
	// last, and the second has the greater number.
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, second)))
	e.upload(result(t, 2, nil, verdict(t, first)))
	e.requireProposals()

	e.upload(result(t, 3, nil, verdict(t, third)))

	e.requireFindings(3)
	e.requireProposals(proposal{Finding: 3, Candidate: 1, State: "pending", Run: 3})
}

func TestAFindingOfAnotherKeyIsNoCandidate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		doc     func(d map[string]any)
		verdict func(v map[string]any)
	}{
		{"another function", nil, inFunction("handleDownload")},
		{"another category", nil, inCategory("unchecked-input")},
		{"another file", reviewing("src/other.ts"), func(v map[string]any) { v["file"] = "src/other.ts" }},
		{"another profile", alsoProfile("security"), func(v map[string]any) { v["profile"] = "security" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, platformtest.Options{})
			e.upload(result(t, 1, nil, verdict(t, first)))

			e.upload(result(t, 2, tc.doc, verdict(t, second, tc.verdict)))

			e.requireFindings(2)
			e.requireProposals()
		})
	}
}

// reviewing is an edit of a result that has the code-review profile review the file, as a result that cites a finding in it does.
func reviewing(file string) func(d map[string]any) {
	return func(d map[string]any) {
		review := d["meta"].(map[string]any)["profiles"].(map[string]any)["code-review"].(map[string]any)
		review["coverage"] = append(review["coverage"].([]any), map[string]any{"file": file, "status": "reviewed"})
	}
}

// alsoProfile is an edit of a result that has a profile of the name, which reviews what the code-review profile does.
func alsoProfile(name string) func(d map[string]any) {
	return func(d map[string]any) {
		profiles := d["meta"].(map[string]any)["profiles"].(map[string]any)
		var copied any
		if err := json.Unmarshal(mustMarshal(profiles["code-review"]), &copied); err != nil {
			panic(err)
		}
		profiles[name] = copied
	}
}

func mustMarshal(v any) []byte {
	out, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return out
}

func TestAMergedFindingIsNoCandidate(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(result(t, 1, reviewing("src/other.ts"), verdict(t, first), verdict(t, other, func(v map[string]any) { v["file"] = "src/other.ts" })))
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set merged_into = (select id from findings where number = 2), merged_at = now() where number = 1`)
	})

	e.upload(result(t, 2, nil, verdict(t, second)))

	e.requireFindings(3)
	e.requireProposals()
}

// decide writes the proposal of a finding to a candidate as a person decided it, as the owner does, for a test that stands in the
// place of what confirms or splits.
func (e *env) decide(state string, finding, candidate int) {
	e.T.Helper()
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`insert into match_proposals (org_id, project_id, finding_id, candidate_id, run_id, state, decided_by, decided_at)
			select app_org(), f.project_id, f.id, c.id, r.id, $3::text, $4::uuid, now()
			from findings f, findings c, runs r where f.number = $1 and c.number = $2 and r.project_id = f.project_id and r.number = 1`,
			finding, candidate, state, e.person.ID)
	})
}

// remake makes the finding new again in the run that comes next, as a run read late can: it takes the next run's number for its
// first and last run.
func (e *env) remake(finding, run int) {
	e.T.Helper()
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update findings set first_run = $2, last_run = $2 where number = $1", finding, run)
	})
}

// requireNoProposalAgain holds a decided pair out of a proposal: run 1 finds the first finding, run 2 the second, which the first is
// proposed for; the person's decision is the state given, written the way round the row names, and run 3 makes the second new
// again with the first still unfound.
func requireNoProposalAgain(t *testing.T, state string) {
	t.Helper()
	for _, tc := range []struct {
		name    string
		decided func(e *env)
		want    []proposal
	}{
		{"the pair decided as the new finding's own", func(e *env) {
			e.AsOwner(func(o platformtest.Owner) {
				o.Exec("update match_proposals set state = $1, decided_by = $2, decided_at = now()", state, e.person.ID)
			})
		}, []proposal{{Finding: 2, Candidate: 1, State: state, Run: 2}}},
		{"the pair decided the other way round", func(e *env) {
			e.AsOwner(func(o platformtest.Owner) { o.Exec("delete from match_proposals") })
			e.decide(state, 1, 2)
		}, []proposal{{Finding: 1, Candidate: 2, State: state, Run: 1}}},
		{"a control: the pair undecided", func(e *env) {
			e.AsOwner(func(o platformtest.Owner) { o.Exec("delete from match_proposals") })
		}, []proposal{{Finding: 2, Candidate: 1, State: "pending", Run: 3}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, platformtest.Options{})
			e.upload(result(t, 1, nil, verdict(t, first)))
			e.upload(result(t, 2, nil, verdict(t, second)))
			e.requireProposals(proposal{Finding: 2, Candidate: 1, State: "pending", Run: 2})
			tc.decided(e)
			e.remake(2, 3)

			e.upload(result(t, 3, nil, verdict(t, second)))

			e.requireProposals(tc.want...)
		})
	}
}

func TestASplitPairIsNeverProposedAgain(t *testing.T) { requireNoProposalAgain(t, "split") }

func TestAConfirmedPairIsNeverProposedAgain(t *testing.T) { requireNoProposalAgain(t, "confirmed") }

func TestAMovedFindingKeepsItsNumber(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(result(t, 1, nil, verdict(t, first)))

	// The row it cites moved ten lines and its code is the same: the fingerprint is the same, and so is the finding.
	e.upload(result(t, 2, nil, verdict(t, first, func(v map[string]any) { v["line"] = v["line"].(float64) + 10 })))

	e.requireFindings(1)
	e.requireProposals()
	var number, occurrences, lastRun int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&number, &occurrences, &lastRun}, "select number, occurrences, last_run from findings")
	})
	if number != 1 || occurrences != 2 || lastRun != 2 {
		t.Errorf("the finding is #%d, found %d times and last in run %d, want #1, found in runs 1 and 2", number, occurrences, lastRun)
	}
}

// A new finding with the coarse key of one that was suppressed and judged false is proposed as the same, and inherits nothing: its
// own state is open and undecided, whatever the older one's is (T28).
func TestANewFindingWithASuppressedOnesCoarseKeyIsProposedNeverSuppressed(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(result(t, 1, nil, verdict(t, first)))
	e.AsOwner(func(o platformtest.Owner) {
		for _, d := range []struct{ axis, value string }{{"suppression", "suppressed"}, {"judgement", "false"}} {
			o.Exec(`insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id)
				select app_org(), id, $1::text, $2::text, 'person', $3::uuid from findings where number = 1`, d.axis, d.value, e.person.ID)
		}
	})

	e.upload(result(t, 2, nil, verdict(t, second)))

	e.requireProposals(proposal{Finding: 2, Candidate: 1, State: "pending", Run: 2})
	var decisions int
	var judgement *string
	var lifecycle string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&decisions}, "select count(*) from decisions d join findings f on f.id = d.finding_id where f.number = 2")
		o.Scan([]any{&judgement, &lifecycle}, "select judgement, lifecycle from finding_state where number = 2")
	})
	if decisions != 0 || judgement != nil || lifecycle != "open" {
		t.Errorf("the new finding holds %d decisions, judgement %v and lifecycle %q, want none, undecided and open", decisions, judgement, lifecycle)
	}
	var older int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&older}, "select count(*) from decisions d join findings f on f.id = d.finding_id where f.number = 1")
	})
	if older != 2 {
		t.Errorf("the older finding holds %d decisions, want its two", older)
	}
}

// suppress suppresses a finding as the triager does, until its days are over, and fails the test unless it is recorded.
func (e *env) suppress(finding int) {
	e.T.Helper()
	rec := e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", finding), e.triager,
		`{"axis":"suppression","value":"suppressed"}`)
	if rec.Code != http.StatusCreated {
		e.T.Fatalf("suppressing finding %d answered %d %q, want 201", finding, rec.Code, rec.Body)
	}
}

// A suppression is of one finding: another finding of the coarse key of the suppressed one is listed, whether it was found with it or
// made new later and proposed as its edit, and the suppressed finding is back in the queue when its suppression ends (T28).
func TestASuppressionAppliesToOneFindingAndExpires(t *testing.T) {
	clock := platformtest.NewClockWithNanoseconds()
	e := newEnv(t, platformtest.Options{Clock: clock.Now})
	// Run 1 finds two findings of one key, and run 2 only the second, with a third that is the same finding as the first as far as the
	// key can say.
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, second)))
	e.suppress(1)
	if got := e.queued("status:open judgement:undecided"); !slices.Equal(got, []int{2}) {
		t.Fatalf("the queue lists %v, want finding 2 alone: finding 1 is suppressed and finding 2 is not", got)
	}

	e.upload(result(t, 2, nil, verdict(t, second), verdict(t, third)))

	e.requireProposals(proposal{Finding: 3, Candidate: 1, State: "pending", Run: 2})
	if got := e.queued("status:open judgement:undecided"); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("the queue lists %v, want findings 2 and 3: the suppression of finding 1 is of finding 1 alone, and the new finding inherits none", got)
	}
	if got := e.queued("status:all judgement:all suppression:suppressed"); !slices.Equal(got, []int{1}) {
		t.Errorf("suppression:suppressed lists %v, want finding 1 alone", got)
	}

	clock.Advance(181 * 24 * time.Hour)

	if got := e.queued("status:open judgement:undecided"); !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("181 days on, the queue lists %v, want all three: the suppression expired", got)
	}
}

func TestAStoredUnreadRunReadLaterProposesToo(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(result(t, 1, nil, verdict(t, first)))
	// Run 2 is of a release the platform does not hold yet, so it is kept and not read.
	body := result(t, 2, func(d map[string]any) { d["meta"].(map[string]any)["version"] = "9.0.0" }, verdict(t, second))
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/runs", e.triager, string(body)); rec.Code != http.StatusAccepted {
		t.Fatalf("run 2 answered %d %q, want 202", rec.Code, rec.Body)
	}
	e.requireProposals()

	deps := ingest.Deps{
		Store: e.Store, Contracts: platformtest.ContractsHolding(t, "9.0.0"), Limit: 1 << 20,
		AfterRead: []ingest.AfterRead{identity.Propose},
	}
	if err := ingest.ReadPending(context.Background(), deps); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	e.requireFindings(2)
	e.requireProposals(proposal{Finding: 2, Candidate: 1, State: "pending", Run: 2})
}

// noise is n hexadecimal digits that repeat nothing, which compress little.
func noise(n int) string {
	var out strings.Builder
	for i := 0; out.Len() < n; i++ {
		sum := sha256.Sum256(fmt.Append(nil, i))
		out.WriteString(hex.EncodeToString(sum[:]))
	}
	return out.String()[:n]
}

// A key of the database's btree holds at most 2704 bytes, and a path of 4 KiB and a function of 3,000 bytes are past it: the key is
// made of their digests, so that a result with either is read and proposed as any other, and an upload that holds one is not refused
// with a 500 by the index of the key. The vendored schemas hold a function to 64 characters, so the release this test reads is one
// that bounds it no further, as a later one could.
func TestALongPathAndFunctionAreProposedAsAnyOther(t *testing.T) {
	e := newEnv(t, platformtest.Options{Contracts: unboundedFunctions(t)})
	var segments []string
	for text := noise(4096); text != ""; text = text[32:] {
		segments = append(segments, text[:32])
	}
	path := "src/" + strings.Join(segments, "/") + "/handler.ts"
	function := "f" + noise(2999)
	if len(path) < 4096 || len(function) != 3000 {
		t.Fatalf("the path is %d bytes and the function %d, want 4 KiB and 3,000", len(path), len(function))
	}
	longer := func(v map[string]any) { v["file"], v["function"] = path, function }
	edit := func(d map[string]any) {
		asLater(d)
		d["meta"].(map[string]any)["profiles"].(map[string]any)["code-review"].(map[string]any)["coverage"] = []any{map[string]any{"file": path, "status": "reviewed"}}
	}

	e.upload(result(t, 1, edit, verdict(t, first, longer)))
	e.upload(result(t, 2, edit, verdict(t, second, longer)))

	e.requireFindings(2)
	e.requireProposals(proposal{Finding: 2, Candidate: 1, State: "pending", Run: 2})
}

// The proposals are written in the transaction that wrote the run's rows, which no statistics count. Under row-level security
// the digests of a coarse key are never an index condition, so a join the planner may loop reads the project's findings once
// for each new one.
func TestTheProposalsReadEachFindingOfAProjectOnce(t *testing.T) {
	const moved = 1000
	tx := dbtest.New(t).Unanalyzed(t)
	_, second := dbtest.Reviewed(t, tx, dbtest.Findings{Gone: moved, Made: moved})

	var written int64
	visited := dbtest.Visited(t, tx, func(q *db.Queries) (err error) {
		written, err = q.ProposeMatches(context.Background(), second)
		return err
	})

	if written != moved {
		t.Errorf("%d proposals were written, want one for each of the %d findings that moved", written, moved)
	}
	if visited["findings"] > 4*2*moved {
		t.Errorf("the proposals read %d rows of findings in a project of %d, want at most four each", visited["findings"], 2*moved)
	}
}
