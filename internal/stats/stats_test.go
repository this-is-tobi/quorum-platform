package stats_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// env is a platform whose clock a test moves, with a person for each role that reads or decides.
type env struct {
	*platformtest.Platform
	clock                  *platformtest.Clock
	admin, triager, viewer *http.Cookie
}

// newEnv is a platform whose clock reads the real time with a part under a microsecond, which Linux's does and
// macOS's does not, with the projects named.
func newEnv(t testing.TB, projects ...string) *env {
	t.Helper()
	return newEnvOn(t, platformtest.NewClockWithNanoseconds(), projects...)
}

// newEnvOn is newEnv on a clock the test made: a week a test counts by starts on a Monday of its own choosing.
func newEnvOn(t testing.TB, clock *platformtest.Clock, projects ...string) *env {
	t.Helper()
	return newEnvWith(t, platformtest.Options{Clock: clock.Now}, clock, projects...)
}

// newEnvHolding is newEnv on a platform that also holds a release of quorum the vendored ones do not.
func newEnvHolding(t testing.TB, version string, projects ...string) *env {
	t.Helper()
	clock := platformtest.NewClockWithNanoseconds()
	return newEnvWith(t, platformtest.Options{Clock: clock.Now, Contracts: platformtest.ContractsHolding(t, version)}, clock, projects...)
}

func newEnvWith(t testing.TB, opts platformtest.Options, clock *platformtest.Clock, projects ...string) *env {
	t.Helper()
	p := platformtest.New(t, opts)
	for _, slug := range projects {
		p.AddProject(slug)
	}
	e := &env{Platform: p, clock: clock}
	e.admin, _ = p.SignIn("ada", authz.Admin)
	e.triager, _ = p.SignIn("tia", authz.Triager)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	return e
}

func fixtureBytes(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// variant is a fixture as edit changes it, made a run of its own by the duration it states: the same bytes twice
// are one run.
func variant(t testing.TB, name string, n int, edit func(doc map[string]any)) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(fixtureBytes(t, name), &doc); err != nil {
		t.Fatal(err)
	}
	doc["meta"].(map[string]any)["durationMs"] = float64(1000 + n)
	if edit != nil {
		edit(doc)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// upload sends a result to a project as a triager does, and fails the test unless it answers as wanted.
func (e *env) upload(project string, body []byte, want int) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/"+project+"/runs", e.triager, string(body)); rec.Code != want {
		e.T.Fatalf("the upload to %s answered %d %q, want %d", project, rec.Code, rec.Body, want)
	}
}

// read is a fixture uploaded and read.
func (e *env) read(project, name string) {
	e.T.Helper()
	e.upload(project, fixtureBytes(e.T, name), http.StatusCreated)
}

// get reads a path as the viewer does and decodes the answer into out, failing the test unless it is 200.
func get[T any](e *env, path string) T {
	e.T.Helper()
	rec := e.Do(http.MethodGet, path, e.viewer, "")
	var out T
	if rec.Code != http.StatusOK {
		e.T.Fatalf("GET %s answered %d %q", path, rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.T.Fatalf("GET %s: %v in %q", path, err, rec.Body)
	}
	return out
}

// problemOf is the problem a path answers, with its status.
func (e *env) problemOf(path string) (int, map[string]any) {
	e.T.Helper()
	rec := e.Do(http.MethodGet, path, e.viewer, "")
	return rec.Code, platformtest.ProblemOf(e.T, rec)
}

// numbers are the findings of a project by what the fixture says: profile, list and file, as the queue shows them.
func (e *env) numbers(project string) map[string]int {
	e.T.Helper()
	queue := get[findings.Queue](e, "/v1/projects/"+project+"/findings?limit=200&q="+url.QueryEscape("status:all judgement:all list:all"))
	byKey := map[string]int{}
	for _, row := range queue.Rows {
		byKey[row.Profile+"|"+row.List+"|"+row.File] = row.Number
	}
	return byKey
}

// What the fixture of every profile holds, as numbers keys each finding.
const (
	query   = "security|kept|src/db/query.ts"
	handler = "code-review|kept|src/handler.ts"
	save    = "best-practices|kept|src/files/save.ts"
	build   = "performance|kept|src/report/build.ts"
	names   = "team-style|kept|src/names.ts"
	token   = "security-strict|kept|src/auth/token.ts"
	fetch   = "security|unreviewed|src/net/fetch.ts"
)

// decide records a decision as a triager does and returns it: the next of its axis may follow its id.
func (e *env) decide(project string, finding int, body map[string]any) triage.Decision {
	e.T.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		e.T.Fatal(err)
	}
	rec := e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/%s/findings/%d/decisions", project, finding), e.triager, string(data))
	if rec.Code != http.StatusCreated {
		e.T.Fatalf("the decision %v answered %d %q", body, rec.Code, rec.Body)
	}
	var made triage.Decision
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
		e.T.Fatal(err)
	}
	return made
}

// judge is a judgement of a value, with the reason the values that need one take, and the time it took.
func judge(value string, elapsedMs int) map[string]any {
	body := map[string]any{"axis": "judgement", "value": value}
	if elapsedMs > 0 {
		body["elapsedMs"] = elapsedMs
	}
	switch value {
	case "false":
		body["reason"] = "wrong-claim"
	case "not-exploitable":
		body["reason"] = "mitigated"
	}
	return body
}

// at runs fn with the clock at a time, and puts it back: a decision made in it is dated then.
func (e *env) at(when time.Time, fn func()) {
	e.T.Helper()
	back := e.clock.Now()
	e.clock.Advance(when.Sub(back))
	fn()
	e.clock.Advance(back.Sub(e.clock.Now()))
}

// firstSeenAt says when a finding was first seen.
func (e *env) firstSeenAt(project string, finding int, when time.Time) {
	e.T.Helper()
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set first_seen_at = $1 where number = $2 and project_id = (select id from projects where slug = $3)`,
			when.Truncate(time.Microsecond), finding, project)
	})
}

// firstSeen says a finding was first seen a time ago, as of the clock.
func (e *env) firstSeen(project string, finding int, ago time.Duration) {
	e.T.Helper()
	e.firstSeenAt(project, finding, e.clock.Now().Add(-ago))
}

func TestEveryStatsOperationIsInTheRouteTableWithItsPermission(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	want := map[string]routes.Permission{
		"/v1/stats/summary":        authz.FindingsRead,
		"/v1/stats/open":           authz.FindingsRead,
		"/v1/stats/runs":           authz.RunsRead,
		"/v1/stats/age":            authz.FindingsRead,
		"/v1/stats/judgement-time": authz.FindingsRead,
		"/v1/stats/held":           authz.FindingsRead,
		"/v1/stats/proposals":      authz.FindingsRead,
		"/v1/attention":            authz.FindingsRead,
	}
	registered := map[string]routes.Permission{}
	for _, route := range p.Registry.Routes() {
		if route.Method == http.MethodGet {
			registered[route.Pattern] = route.Permission
		}
	}
	for path, permission := range want {
		if got, found := registered[path]; !found || got != permission {
			t.Errorf("GET %s is in the route table with %q (%v), want %q", path, got, found, permission)
		}
		item := p.API.OpenAPI().Paths[path]
		var op *huma.Operation
		if item != nil {
			op = item.Get
		}
		if op == nil || op.Extensions["x-permission"] != string(permission) {
			t.Errorf("the document's GET %s is %+v, want x-permission %s", path, op, permission)
		}
	}
	for path := range registered {
		if strings.HasPrefix(path, "/v1/stats/") && want[path] == "" {
			t.Errorf("GET %s is registered and this test does not name it", path)
		}
	}
}

func TestEveryStatsOperationTakesTheRoleItsPermissionNames(t *testing.T) {
	e := newEnv(t, "alpha")
	nobody, _ := e.SignIn("nina", "")
	for _, path := range []string{
		"/v1/stats/summary", "/v1/stats/open?by=project", "/v1/stats/runs?project=alpha", "/v1/stats/age", "/v1/stats/judgement-time",
		"/v1/stats/held?project=alpha&by=level", "/v1/stats/proposals", "/v1/attention",
	} {
		if rec := e.Do(http.MethodGet, path, e.viewer, ""); rec.Code != http.StatusOK {
			t.Errorf("a viewer's GET %s answered %d %q, want 200", path, rec.Code, rec.Body)
		}
		if rec := e.Do(http.MethodGet, path, nobody, ""); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s by a person with no role answered %d, want 403", path, rec.Code)
		}
		if rec := e.Do(http.MethodGet, path, nil, ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s with no session answered %d, want 401", path, rec.Code)
		}
	}
}

// secretOrganization writes another organization with a project that holds a run of every kind, a finding judged
// true and a gap, as the owner does, with that organization bound: the one thing no aggregate of the first
// organization may count.
func (e *env) secretOrganization() (slug string, org uuid.UUID) {
	e.T.Helper()
	theirs := e.DB.SecondOrg(e.T)
	owner := e.DB.Connect(e.T, e.DB.OwnerConfig)
	ctx := e.T.Context()
	tx, err := owner.Begin(ctx)
	if err != nil {
		e.T.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	project, finding, occurrence := uuid.New(), uuid.New(), uuid.New()
	run := func(number int, status, version, extra string) string {
		id := uuid.New()
		return fmt.Sprintf(`insert into runs (id, org_id, project_id, number, provenance, quorum_version, view, digest, bytes_gz, size_bytes, status, profiles, meta, counts, refusal)
			values ('%s', '%s', '%s', %d, 'upload', '%s', 'full', decode('%s', 'hex'), '\x00', 2, '%s', '{code-review}', %s)`,
			id, theirs, project, number, version, strings.ReplaceAll(uuid.NewString(), "-", ""), status, extra)
	}
	statements := []string{
		"select set_config('app.org', '" + theirs.String() + "', true)",
		fmt.Sprintf(`insert into projects (id, org_id, slug, name) values ('%s', '%s', 'secret', 'Secret')`, project, theirs),
		run(1, "read", "0.18.0", `'{"incomplete":[{"profile":"code-review","reason":"vote-failed","file":"a.ts","detail":"d"}],"usage":{"inputTokens":9,"outputTokens":9}}', '{}', null`),
		run(2, "refused", "0.18.0", `null, null, '{"code":"result.invalid","title":"A secret title."}'`),
		run(3, "stored-unread", "9.0.0", `null, null, null`),
		fmt.Sprintf(`insert into findings (id, org_id, project_id, number, fingerprint, profile, file, category, first_run, last_run, first_seen_at, last_seen_at)
			values ('%s', '%s', '%s', 1, 'secret-fingerprint', 'code-review', 'a.ts', 'injection', 1, 1, now() - interval '40 days', now())`, finding, theirs, project),
		fmt.Sprintf(`insert into occurrences (id, org_id, run_id, finding_id, list, position, confidence, kept_votes, total_votes)
			select '%s', '%s', r.id, '%s', 'kept', 0, 'high', 3, 3 from runs r where r.number = 1 and r.project_id = '%s'`, occurrence, theirs, finding, project),
		fmt.Sprintf(`insert into decisions (org_id, finding_id, axis, value, decider_type, decision_ms) values ('%s', '%s', 'judgement', 'true', 'person', 1234)`, theirs, finding),
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement); err != nil {
			e.T.Fatalf("seeding the other organization: %v in %.80q", err, strings.Join(strings.Fields(statement), " "))
		}
	}
	if err := tx.Commit(ctx); err != nil {
		e.T.Fatal(err)
	}
	return "secret", theirs
}

func TestStatsOfAnotherOrganizationAreNeverRead(t *testing.T) {
	e := newEnv(t, "alpha")
	e.read("alpha", "minimal.json")
	n := e.numbers("alpha")
	e.decide("alpha", n[handler], judge("true", 2000))
	secret, theirs := e.secretOrganization()

	// What the other organization holds is there to be read as its own: an owner bound to it counts it.
	var theirOpen int
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("select set_config('app.org', $1, true)", theirs.String())
		o.Scan([]any{&theirOpen}, "select count(*) from finding_state")
	})
	if theirOpen != 1 {
		t.Fatalf("the other organization's view holds %d findings to its owner, want 1: the seed proves nothing if nobody can read it", theirOpen)
	}
	if got := get[stats.OrgSummary](e, "/v1/stats/summary"); got.Projects != 1 || got.Open.Count != 1 || got.Undecided.Count != 0 ||
		got.JudgedLast7Days != 1 || got.RunsLast7Days != (stats.RunsWeek{Count: 1}) {
		t.Errorf("the summary is %+v, want the first organization's one project, one open finding, one judged and one run", got)
	}
	if got := get[stats.OpenStats](e, "/v1/stats/open?by=project"); len(got.Groups) != 1 || got.Groups[0].Key != "alpha" || got.Groups[0].Open.Count != 1 {
		t.Errorf("the open findings by project are %+v, want alpha alone", got.Groups)
	}
	if got := get[stats.AgeStats](e, "/v1/stats/age"); got.Bins[0].Undecided.Count+got.Bins[1].Undecided.Count+got.Bins[2].Undecided.Count+got.Bins[3].Undecided.Count != 0 {
		t.Errorf("the age bins are %+v, want none undecided: the other organization's finding is 40 days old and undecided nowhere here", got.Bins)
	}
	if got := get[stats.Attention](e, "/v1/attention"); len(got.Items) != 0 {
		t.Errorf("attention lists %+v, want nothing: a refused run, a stored one, a gap and an old finding are the other organization's", got.Items)
	}
	if got := get[stats.JudgementTimeStats](e, "/v1/stats/judgement-time"); sumJudged(got) != 1 {
		t.Errorf("the judgement time counts %d first judgements, want the one of this organization", sumJudged(got))
	}
	for _, path := range []string{
		"/v1/stats/open?by=profile&project=" + secret, "/v1/stats/open?by=folder&project=" + secret, "/v1/stats/runs?project=" + secret, "/v1/stats/age?project=" + secret,
		"/v1/stats/judgement-time?project=" + secret, "/v1/stats/held?by=level&project=" + secret, "/v1/attention?project=" + secret,
	} {
		status, problem := e.problemOf(path)
		if status != http.StatusNotFound || problem["code"] != "project.not-found" || problem["title"] != "No such project." {
			t.Errorf("GET %s answered %d %v, want 404 project.not-found", path, status, problem)
		}
	}
	if list := get[[]map[string]any](e, "/v1/projects"); len(list) != 1 || list[0]["slug"] != "alpha" {
		t.Errorf("the project list is %v, want alpha alone", list)
	}
}

func sumJudged(s stats.JudgementTimeStats) int {
	total := 0
	for _, week := range s.Weeks {
		total += week.Judged
	}
	return total
}
