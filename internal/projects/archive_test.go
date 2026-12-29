package projects_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
)

const archivedTitle = "acme is archived: it takes no new result."

// archiveEnv is a platform whose clock is the test's, with the project acme, and a person for each role.
type archiveEnv struct {
	*platformtest.Platform
	clock                  *platformtest.Clock
	admin, triager, viewer *http.Cookie
	// ada is the admin as the platform names them.
	ada string
}

func newArchiveEnv(t *testing.T, opts platformtest.Options) *archiveEnv {
	t.Helper()
	clock := platformtest.NewClockWithNanoseconds()
	opts.Clock = clock.Now
	p := platformtest.New(t, opts)
	e := &archiveEnv{Platform: p, clock: clock, ada: "Ada"}
	e.admin, _ = p.SignIn("ada", authz.Admin)
	e.triager, _ = p.SignIn("tia", authz.Triager)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	acme(t, p, e.admin)
	return e
}

func (e *archiveEnv) post(path string, cookie *http.Cookie) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do(http.MethodPost, "/v1/projects/acme/"+path, cookie, "")
}

func (e *archiveEnv) archived() map[string]any {
	e.T.Helper()
	rec := e.post("archive", e.admin)
	if rec.Code != http.StatusOK {
		e.T.Fatalf("archiving answered %d %q", rec.Code, rec.Body)
	}
	var project map[string]any
	decode(e.T, rec, &project)
	return project
}

func result(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// variant is minimal.json made a result of its own by the duration it states: the same bytes twice are one run.
func variant(t *testing.T, n int) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(result(t, "minimal.json"), &doc); err != nil {
		t.Fatal(err)
	}
	doc["meta"].(map[string]any)["durationMs"] = float64(1000 + n)
	return mustJSON(t, doc)
}

// timeOf reads a time the API wrote.
func timeOf(t *testing.T, v any) time.Time {
	t.Helper()
	text, _ := v.(string)
	at, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		t.Fatalf("%v is no time: %v", v, err)
	}
	return at
}

func (e *archiveEnv) upload(body []byte) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do(http.MethodPost, "/v1/projects/acme/runs", e.triager, string(body))
}

// decide judges the finding true, or resolves it: two decisions of their own, neither of which follows the other.
func (e *archiveEnv) decide(axis, value string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do(http.MethodPost, "/v1/projects/acme/findings/1/decisions", e.triager, `{"axis":"`+axis+`","value":"`+value+`"}`)
}

func (e *archiveEnv) count(sql string) int {
	e.T.Helper()
	var n int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, sql) })
	return n
}

func TestArchiveAndRestoreAreIdempotent(t *testing.T) {
	e := newArchiveEnv(t, platformtest.Options{})
	before := e.Do(http.MethodGet, "/v1/projects/acme", e.viewer, "")
	if before.Code != http.StatusOK {
		t.Fatalf("reading answered %d %q", before.Code, before.Body)
	}

	t.Run("a project that is active is restored unchanged", func(t *testing.T) {
		rec := e.post("restore", e.admin)

		var got map[string]any
		decode(t, rec, &got)
		if rec.Code != http.StatusOK || got["archivedAt"] != nil || got["archivedBy"] != nil || got["slug"] != "acme" {
			t.Errorf("answered %d %v, want 200 and the active project", rec.Code, got)
		}
	})

	archivedAt := store.Timestamp(e.clock.Now())
	first := e.archived()

	t.Run("archiving keeps when and by whom", func(t *testing.T) {
		if got := timeOf(t, first["archivedAt"]); !got.Equal(archivedAt) {
			t.Errorf("archivedAt = %v, want %s, the test clock", got, archivedAt)
		}
		if by, _ := first["archivedBy"].(map[string]any); by["name"] != e.ada {
			t.Errorf("archivedBy = %v, want the admin %s", first["archivedBy"], e.ada)
		}
		if first["slug"] != "acme" || first["name"] != "Acme" {
			t.Errorf("the archived project reads %v, want the project as it was", first)
		}
	})

	t.Run("archiving again changes nothing, whoever does it and whenever", func(t *testing.T) {
		other, _ := e.SignIn("bob", authz.Admin)
		e.clock.Advance(time.Hour)

		rec := e.post("archive", other)

		var again map[string]any
		decode(t, rec, &again)
		if rec.Code != http.StatusOK || again["archivedAt"] != first["archivedAt"] || !reflect.DeepEqual(again["archivedBy"], first["archivedBy"]) {
			t.Errorf("answered %d %v, want 200 and the first archive's time and person %v", rec.Code, again, first)
		}
	})

	t.Run("the project reads archived, and lists as archived", func(t *testing.T) {
		rec := e.Do(http.MethodGet, "/v1/projects/acme", e.viewer, "")

		var got map[string]any
		decode(t, rec, &got)
		if got["archivedAt"] != first["archivedAt"] || !reflect.DeepEqual(got["archivedBy"], first["archivedBy"]) {
			t.Errorf("GET answered %v, want the archive %v", got, first)
		}
	})

	t.Run("restoring clears both", func(t *testing.T) {
		rec := e.post("restore", e.admin)

		var got map[string]any
		decode(t, rec, &got)
		if rec.Code != http.StatusOK || got["archivedAt"] != nil || got["archivedBy"] != nil {
			t.Errorf("answered %d %v, want 200 and the active project", rec.Code, got)
		}
		if n := e.count("select count(*) from projects where archived_at is not null or archived_by is not null"); n != 0 {
			t.Errorf("%d projects keep an archive after a restore, want none", n)
		}
		if again := e.post("restore", e.admin); again.Code != http.StatusOK {
			t.Errorf("restoring again answered %d %q, want 200", again.Code, again.Body)
		}
	})

	t.Run("a later archive is a new one", func(t *testing.T) {
		e.clock.Advance(time.Hour)
		next := e.archived()
		if got := timeOf(t, next["archivedAt"]); !got.Equal(store.Timestamp(e.clock.Now())) || got.Equal(archivedAt) {
			t.Errorf("archivedAt = %v, want the new time %s", got, store.Timestamp(e.clock.Now()))
		}
	})

	t.Run("only an admin archives or restores, and the project must exist", func(t *testing.T) {
		for name, cookie := range map[string]*http.Cookie{"a triager": e.triager, "a viewer": e.viewer} {
			for _, action := range []string{"archive", "restore"} {
				rec := e.post(action, cookie)

				problem := platformtest.ProblemOf(t, rec)
				if rec.Code != http.StatusForbidden || problem["code"] != "authz.denied" {
					t.Errorf("%s doing %s got %d %v, want 403 authz.denied", name, action, rec.Code, problem)
				}
			}
		}
		for _, action := range []string{"archive", "restore"} {
			rec := e.Do(http.MethodPost, "/v1/projects/nowhere/"+action, e.admin, "")

			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusNotFound || problem["code"] != "project.not-found" {
				t.Errorf("%s of a project nobody added got %d %v, want 404 project.not-found", action, rec.Code, problem)
			}
		}
	})
}

func TestListProjectsTakesArchived(t *testing.T) {
	e := newArchiveEnv(t, platformtest.Options{})
	e.AddProject("beta")
	e.archived()

	slugs := func(query string) (int, []string) {
		rec := e.Do(http.MethodGet, "/v1/projects"+query, e.viewer, "")
		var listed []struct {
			Slug       string
			ArchivedAt *time.Time
		}
		if rec.Code == http.StatusOK {
			decode(t, rec, &listed)
		}
		var out []string
		for _, project := range listed {
			out = append(out, project.Slug)
		}
		return rec.Code, out
	}
	for query, want := range map[string]string{
		"":                  "beta",
		"?archived=exclude": "beta",
		"?archived=include": "acme beta",
		"?archived=only":    "acme",
	} {
		code, got := slugs(query)
		if code != http.StatusOK || strings.Join(got, " ") != want {
			t.Errorf("GET /v1/projects%s answered %d %v, want %s", query, code, got, want)
		}
	}

	rec := e.Do(http.MethodGet, "/v1/projects?archived=all", e.viewer, "")

	problem := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" {
		t.Errorf("archived=all answered %d %v, want 422 request.invalid", rec.Code, problem)
	}
}

// readsOf are the reads that answer 200 for a project, whatever its state: each the path and whether the answer
// is the same after an archive, which the project's own is not.
var readsOf = []struct {
	path     string
	sameBody bool
}{
	{"/v1/projects/acme", false},
	{"/v1/projects/acme/findings", true},
	{"/v1/projects/acme/findings/1", true},
	{"/v1/projects/acme/runs", true},
	{"/v1/projects/acme/runs/1", true},
	{"/v1/projects/acme/runs/1/result", true},
	{"/v1/stats/open?by=profile&project=acme", true},
	{"/v1/stats/open?by=folder&project=acme", true},
	{"/v1/stats/age?project=acme", true},
	{"/v1/stats/judgement-time?project=acme", true},
	{"/v1/stats/held?by=level&project=acme", true},
	{"/v1/stats/proposals?project=acme", true},
	{"/v1/stats/runs?project=acme", true},
	{"/v1/attention?project=acme", true},
}

func TestAnArchivedProjectRefusesUploadsAndDecisions(t *testing.T) {
	e := newArchiveEnv(t, platformtest.Options{})
	if rec := e.upload(result(t, "minimal.json")); rec.Code != http.StatusCreated {
		t.Fatalf("the first upload answered %d %q", rec.Code, rec.Body)
	}
	if rec := e.decide("judgement", "true"); rec.Code != http.StatusCreated {
		t.Fatalf("the first decision answered %d %q", rec.Code, rec.Body)
	}
	before := map[string]string{}
	for _, read := range readsOf {
		rec := e.Do(http.MethodGet, read.path, e.viewer, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s answered %d %q before the archive", read.path, rec.Code, rec.Body)
		}
		before[read.path] = rec.Body.String()
	}
	runs, decisions := e.count("select count(*) from runs"), e.count("select count(*) from decisions")
	nextRun := e.count("select next_run from projects")
	e.archived()

	t.Run("an upload is refused and stores no run", func(t *testing.T) {
		for name, body := range map[string][]byte{
			"a result":              variant(t, 2),
			"bytes stored already":  result(t, "minimal.json"),
			"a result of a release": result(t, "newer.json"),
			// The refusal comes before the bytes are parsed: an archived project is no place to learn they are no JSON.
			"bytes that are no JSON": []byte("no"),
		} {
			rec := e.upload(body)

			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusConflict || problem["code"] != "project.archived" || problem["title"] != archivedTitle {
				t.Errorf("%s answered %d %v, want 409 project.archived with its words", name, rec.Code, problem)
			}
		}
		if n := e.count("select count(*) from runs"); n != runs {
			t.Errorf("%d runs after the refused uploads, want the %d there were", n, runs)
		}
		if n := e.count("select next_run from projects"); n != nextRun {
			t.Errorf("the next run is %d, want %d: no number was taken", n, nextRun)
		}
	})

	t.Run("a decision is refused and records nothing", func(t *testing.T) {
		rec := e.decide("lifecycle", "resolved")

		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusConflict || problem["code"] != "project.archived" || problem["title"] != archivedTitle {
			t.Errorf("answered %d %v, want 409 project.archived with its words", rec.Code, problem)
		}
		if n := e.count("select count(*) from decisions"); n != decisions {
			t.Errorf("%d decisions after the refused one, want the %d there were", n, decisions)
		}
	})

	t.Run("every read answers as before", func(t *testing.T) {
		for _, read := range readsOf {
			rec := e.Do(http.MethodGet, read.path, e.viewer, "")

			if rec.Code != http.StatusOK {
				t.Errorf("GET %s answered %d %q, want 200", read.path, rec.Code, rec.Body)
			}
			if read.sameBody && rec.Body.String() != before[read.path] {
				t.Errorf("GET %s answered %q after the archive, want what it answered before: %q", read.path, rec.Body, before[read.path])
			}
		}
	})

	t.Run("a restored project takes results again", func(t *testing.T) {
		if rec := e.post("restore", e.admin); rec.Code != http.StatusOK {
			t.Fatalf("restoring answered %d %q", rec.Code, rec.Body)
		}

		if rec := e.upload(variant(t, 2)); rec.Code != http.StatusCreated {
			t.Errorf("an upload answered %d %q, want 201", rec.Code, rec.Body)
		}
		if rec := e.decide("lifecycle", "resolved"); rec.Code != http.StatusCreated {
			t.Errorf("a decision answered %d %q, want 201", rec.Code, rec.Body)
		}
	})
}

// waitForBlocked waits until n backends of the test's database wait for a lock, which is the moment the
// transactions the test ordered are each where it put them.
func waitForBlocked(t *testing.T, p *platformtest.Platform, n int) {
	t.Helper()
	conn := p.DB.Super(t)
	platformtest.WaitFor(t, func() bool {
		var waiting int
		err := conn.QueryRow(context.Background(),
			"select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and state = 'active'", p.DB.Name).Scan(&waiting)
		return err == nil && waiting >= n
	})
}

// archiveHeld begins the archive of acme as the app does, as another connection, and leaves it uncommitted:
// it holds the project's row, and what reads the row for a write waits. It returns what commits it, which the
// test's end rolls back when it was not called.
func (e *archiveEnv) archiveHeld() (commit func()) {
	e.T.Helper()
	ctx := context.Background()
	archiving, err := e.DB.Connect(e.T, e.DB.AppConfig).Begin(ctx)
	if err != nil {
		e.T.Fatal(err)
	}
	e.T.Cleanup(func() { _ = archiving.Rollback(ctx) })
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"select set_config('app.org', $1, true)", []any{e.Store.Org().String()}},
		{"update projects set archived_at = $1, archived_by = (select id from principals where subject = 'ada') where slug = 'acme'", []any{e.clock.Now()}},
	} {
		if _, err := archiving.Exec(ctx, statement.sql, statement.args...); err != nil {
			e.T.Fatal(err)
		}
	}
	return func() {
		e.T.Helper()
		if err := archiving.Commit(ctx); err != nil {
			e.T.Fatal(err)
		}
	}
}

func TestAnArchiveThatCommitsFirstRefusesTheWrite(t *testing.T) {
	t.Run("an archive that is not committed yet holds the decision, which is refused once it commits", func(t *testing.T) {
		e := newArchiveEnv(t, platformtest.Options{})
		if rec := e.upload(result(t, "minimal.json")); rec.Code != http.StatusCreated {
			t.Fatalf("the upload answered %d %q", rec.Code, rec.Body)
		}
		decisions := e.count("select count(*) from decisions")
		commitArchive := e.archiveHeld()

		var decided *httptest.ResponseRecorder
		var wg sync.WaitGroup
		wg.Go(func() { decided = e.decide("judgement", "true") })
		// The decision reads the project's state for share, and waits for the archive that holds the row: it is
		// the archive that commits first.
		waitForBlocked(t, e.Platform, 1)
		commitArchive()
		wg.Wait()

		problem := platformtest.ProblemOf(t, decided)
		if decided.Code != http.StatusConflict || problem["code"] != "project.archived" {
			t.Errorf("the decision answered %d %v, want 409 project.archived", decided.Code, problem)
		}
		if n := e.count("select count(*) from decisions"); n != decisions {
			t.Errorf("%d decisions, want the %d there were: the refused one wrote nothing", n, decisions)
		}
	})

	t.Run("an archive that commits while an upload waits for the project's row refuses the upload", func(t *testing.T) {
		e := newArchiveEnv(t, platformtest.Options{})
		runs := e.count("select count(*) from runs")
		commitArchive := e.archiveHeld()

		// The early read does not wait, and sees an archive that is not committed as it is not: the upload goes on
		// to take the next number, which is the read that decides, and waits for the row.
		var uploaded *httptest.ResponseRecorder
		var wg sync.WaitGroup
		wg.Go(func() { uploaded = e.upload(result(t, "minimal.json")) })
		waitForBlocked(t, e.Platform, 1)
		commitArchive()
		wg.Wait()

		problem := platformtest.ProblemOf(t, uploaded)
		if uploaded.Code != http.StatusConflict || problem["code"] != "project.archived" || problem["title"] != archivedTitle {
			t.Errorf("the upload answered %d %v, want 409 project.archived with its words", uploaded.Code, problem)
		}
		if n := e.count("select count(*) from runs"); n != runs {
			t.Errorf("%d runs, want the %d there were: the refused upload stored none", n, runs)
		}
		if n := e.count("select next_run from projects"); n != 1 {
			t.Errorf("the next run is %d, want 1: the number the upload took was given back", n)
		}
	})

	t.Run("a decision that holds the share lock first holds the archive until it ends", func(t *testing.T) {
		e := newArchiveEnv(t, platformtest.Options{})
		if rec := e.upload(result(t, "minimal.json")); rec.Code != http.StatusCreated {
			t.Fatalf("the upload answered %d %q", rec.Code, rec.Body)
		}
		// The test holds the decisions' table, so that the decision, which reads the project's state for share
		// before it reads any decision, stops after it holds the share lock and before it is done.
		ctx := context.Background()
		holding, err := e.DB.Connect(t, e.DB.OwnerConfig).Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = holding.Rollback(ctx) })
		if _, err := holding.Exec(ctx, "lock table decisions in access exclusive mode"); err != nil {
			t.Fatal(err)
		}

		var decided, archivedRec *httptest.ResponseRecorder
		var wg sync.WaitGroup
		wg.Go(func() { decided = e.decide("judgement", "true") })
		waitForBlocked(t, e.Platform, 1)
		wg.Go(func() { archivedRec = e.post("archive", e.admin) })
		// Two wait: the decision for the table, and the archive for the decision's share lock.
		waitForBlocked(t, e.Platform, 2)
		if err := holding.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		wg.Wait()

		if decided.Code != http.StatusCreated {
			t.Errorf("the decision answered %d %q, want 201: it held the project first", decided.Code, decided.Body)
		}
		if archivedRec.Code != http.StatusOK {
			t.Errorf("the archive answered %d %q, want 200 once the decision ended", archivedRec.Code, archivedRec.Body)
		}
		if n := e.count("select count(*) from decisions"); n != 1 {
			t.Errorf("%d decisions, want the one that held the project first", n)
		}
		if again := e.decide("lifecycle", "resolved"); again.Code != http.StatusConflict {
			t.Errorf("a decision after the archive answered %d %q, want 409", again.Code, again.Body)
		}
	})
}

func TestAStoredRunOfAnArchivedProjectIsStillReadOnceThePlatformHoldsItsRelease(t *testing.T) {
	e := newArchiveEnv(t, platformtest.Options{})
	if rec := e.upload(result(t, "newer.json")); rec.Code != http.StatusAccepted {
		t.Fatalf("the upload answered %d %q, want 202: stored, not read", rec.Code, rec.Body)
	}
	e.archived()
	if n := e.count("select count(*) from runs where status = 'stored-unread'"); n != 1 {
		t.Fatalf("%d runs stored unread, want the one", n)
	}

	// The platform is started again with the release vendored: the run it stored is read, which is no new result.
	updated := platformtest.ContractsHolding(t, "9.0.0")
	if err := ingest.ReadPending(context.Background(), ingest.Deps{Store: e.Store, Contracts: updated, Limit: 1 << 20}); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	if n := e.count("select count(*) from runs where status = 'read'"); n != 1 {
		t.Errorf("%d runs read, want the stored one", n)
	}
	rec := e.Do(http.MethodGet, "/v1/projects/acme/runs/1", e.viewer, "")
	var run map[string]any
	decode(t, rec, &run)
	if rec.Code != http.StatusOK || run["status"] != "read" {
		t.Errorf("the run answered %d %v, want it read", rec.Code, run)
	}
}
