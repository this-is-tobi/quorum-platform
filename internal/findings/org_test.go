package findings_test

import (
	"cmp"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// orgAt reads a page of the queue across projects as a viewer does, with the parameters given.
func (e *env) orgAt(params url.Values) (*httptest.ResponseRecorder, findings.Queue) {
	e.T.Helper()
	rec := e.Do(http.MethodGet, "/v1/findings?"+params.Encode(), e.viewer, "")
	if rec.Code != http.StatusOK {
		return rec, findings.Queue{}
	}
	return rec, decoded[findings.Queue](e.T, rec)
}

// org reads the queue across projects as the filter line keeps it, all of it on one page.
func (e *env) org(q string) findings.Queue {
	e.T.Helper()
	rec, queue := e.orgAt(url.Values{"q": {q}, "limit": {"200"}})
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the queue across projects for %q answered %d %q", q, rec.Code, rec.Body)
	}
	return queue
}

// slugsOf counts the rows of a queue by the project each names.
func slugsOf(t *testing.T, queue findings.Queue) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, r := range queue.Rows {
		if r.Project == nil {
			t.Fatalf("the row of %s on the queue across projects names no project", keyOf(r))
		}
		out[r.Project.Slug]++
	}
	return out
}

// withThreeProjects is alpha, which holds the fixture of every profile and a second run, beta, which holds the minimal
// result, and gamma, which holds it too and is archived.
func withThreeProjects(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.AddProject("beta")
	e.AddProject("gamma")
	e.upload("alpha", fixtureBytes(t, "all-profiles.json"))
	second := fixture(t, "all-profiles.json")
	second["meta"].(map[string]any)["durationMs"] = 2000.0
	e.upload("alpha", encode(t, second))
	e.upload("beta", fixtureBytes(t, "minimal.json"))
	e.upload("gamma", fixtureBytes(t, "minimal.json"))
	if rec := e.Do(http.MethodPost, "/v1/projects/gamma/archive", e.admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving gamma answered %d %q", rec.Code, rec.Body)
	}
	return e
}

func TestTheQueueAcrossProjectsListsActiveProjects(t *testing.T) {
	e := withThreeProjects(t)

	queue := e.org(everything)
	if got := slugsOf(t, queue); !slices.Equal([]int{got["alpha"], got["beta"], got["gamma"]}, []int{9, 1, 0}) {
		t.Errorf("the queue across projects lists %v, want alpha's 9 and beta's 1, and nothing of the archived gamma", got)
	}
	if queue.Shown != 10 || queue.Total != 10 || queue.LastRun != nil || queue.ReadRuns != 3 {
		t.Errorf("the queue says %d of %d with %d runs read and the last run %+v, want 10 of 10, 3 runs, and no last run", queue.Shown, queue.Total, queue.ReadRuns, queue.LastRun)
	}
	for _, r := range queue.Rows {
		if r.Project.Name != r.Project.Slug {
			t.Errorf("the row of %s names the project %+v, want its slug and the name it was added under", keyOf(r), r.Project)
		}
	}

	// A project the filter names is listed, archived or not; one that does not exist lists nothing.
	named := e.org(everything + " project:gamma")
	if got := slugsOf(t, named); got["gamma"] != 1 || len(got) != 1 || named.Shown != 1 || named.Total != 1 || named.ReadRuns != 1 {
		t.Errorf("project:gamma lists %v, says %d of %d and %d runs read, want the archived project's one finding", got, named.Shown, named.Total, named.ReadRuns)
	}
	if one := e.org(everything + " project:beta"); len(one.Rows) != 1 || one.Rows[0].Project.Slug != "beta" || one.ReadRuns != 1 {
		t.Errorf("project:beta lists %v with %d runs read, want beta's finding alone", slugsOf(t, one), one.ReadRuns)
	}
	if none := e.org(everything + " project:nothing"); len(none.Rows) != 0 || none.Shown != 0 || none.Total != 0 || none.ReadRuns != 0 {
		t.Errorf("project:nothing lists %d rows, says %d of %d and %d runs read, want none", len(none.Rows), none.Shown, none.Total, none.ReadRuns)
	}
	if said := e.org(everything + " project:alpha project:beta"); slugsOf(t, said)["beta"] != 1 || len(said.Rows) != 1 {
		t.Errorf("a project said twice lists %v, want the last said", slugsOf(t, said))
	}

	// The words of a project's queue filter the queue across projects too.
	if kept := e.org("status:all judgement:all level:high file:handler"); slugsOf(t, kept)["alpha"] != 1 || slugsOf(t, kept)["beta"] != 1 {
		t.Errorf("level:high file:handler lists %v, want alpha's and beta's", slugsOf(t, kept))
	}
	if in := e.org("status:all judgement:all level:high folder:src"); slugsOf(t, in)["alpha"] == 0 || slugsOf(t, in)["beta"] != 1 {
		t.Errorf("level:high folder:src lists %v, want alpha's and beta's", slugsOf(t, in))
	}

	// A project's own queue reads its own findings, archived or not, names no project in its rows, and counts the project's runs.
	_, alpha := e.queueAt(url.Values{"q": {everything}, "limit": {"200"}})
	if alpha.ReadRuns != 2 || alpha.Shown != 9 || alpha.Rows[0].Project != nil {
		t.Errorf("alpha's queue says %d of %d with %d runs read and the project %v of a row, want 9, 2 runs and none", alpha.Shown, alpha.Total, alpha.ReadRuns, alpha.Rows[0].Project)
	}
	rec := e.Do(http.MethodGet, "/v1/projects/gamma/findings?q="+url.QueryEscape(everything), e.viewer, "")
	if gamma := decoded[findings.Queue](t, rec); rec.Code != http.StatusOK || gamma.Shown != 1 || gamma.ReadRuns != 1 {
		t.Errorf("the archived project's own queue answered %d %q, want it read all the same", rec.Code, rec.Body)
	}
}

func TestTheQueueAcrossProjectsHasItsOwnWordAndItsOwnRoute(t *testing.T) {
	e := withThreeProjects(t)

	for _, row := range []struct {
		name, target string
		status       int
		code, title  string
	}{
		{"the word project on a project's queue", "/v1/projects/alpha/findings?q=project:beta", http.StatusUnprocessableEntity, "filter.unknown",
			"Unknown filter project: use status, judgement, profile, list, file, folder, level, run, new, age, identity or suppression."},
		{"an unknown word across projects", "/v1/findings?q=colour:red", http.StatusUnprocessableEntity, "filter.unknown",
			"Unknown filter colour: use status, judgement, profile, list, file, folder, level, run, new, age, identity, suppression or project."},
		{"the word project with no slug", "/v1/findings?q=project:", http.StatusUnprocessableEntity, "filter.invalid", "Filter project takes a project's slug."},
		{"a line that is no text", "/v1/findings?q=project:%FF", http.StatusUnprocessableEntity, "filter.invalid", "The filter line may not hold U+0000 or bytes that are no text."},
		{"a project's cursor across projects", "/v1/findings?cursor=" + firstCursor(t, e), http.StatusUnprocessableEntity, "request.invalid",
			"The request is not valid: cursor: it is not one this platform gave."},
		{"the queue with no role", "/v1/findings", http.StatusForbidden, "authz.denied", "Your role cannot do this."},
	} {
		cookie := e.viewer
		if row.name == "the queue with no role" {
			cookie, _ = e.SignIn("nora", "")
		}
		rec := e.Do(http.MethodGet, row.target, cookie, "")
		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != row.status || problem["code"] != row.code || problem["title"] != row.title {
			t.Errorf("%s answered %d %v, want %d %s %q", row.name, rec.Code, problem, row.status, row.code, row.title)
		}
	}
	if rec := e.Do(http.MethodGet, "/v1/findings", nil, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("the queue across projects with no session answered %d, want 401", rec.Code)
	}
	// Nothing the filter names can be a project of another organization: the queue reads the one it is bound to.
	if found := e.org("status:all judgement:all list:all project:' or 1=1 --"); len(found.Rows) != 0 {
		t.Errorf("a slug that is a statement listed %d rows, want none", len(found.Rows))
	}
}

// firstCursor is a cursor a project's queue gives, of a page of one.
func firstCursor(t *testing.T, e *env) string {
	t.Helper()
	_, queue := e.queueAt(url.Values{"q": {everything}, "limit": {"1"}})
	if queue.Next == "" {
		t.Fatal("a page of one has no next")
	}
	return queue.Next
}

func TestACursorWalksTheQueueAcrossProjectsWithoutRepeatOrGapWhenProjectsTie(t *testing.T) {
	// Alpha and beta hold the same result: every finding of the one has its twin in the other at the same place, with
	// the same number, which no key of a sort but the project tells apart.
	e := newEnv(t)
	e.AddProject("beta")
	e.upload("alpha", fixtureBytes(t, "all-profiles.json"))
	e.upload("beta", fixtureBytes(t, "all-profiles.json"))
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set first_seen_at = '2026-01-01T00:00:00Z', last_seen_at = '2026-02-01T00:00:00Z'`)
	})
	for _, sort := range sorts {
		t.Run(sort, func(t *testing.T) {
			_, whole := e.orgAt(url.Values{"q": {everything}, "sort": {sort}, "limit": {"200"}})
			if len(whole.Rows) != 18 {
				t.Fatalf("the queue across projects lists %d findings, want 18", len(whole.Rows))
			}
			var joined []string
			cursor := ""
			for page := 0; page < 20; page++ {
				params := url.Values{"q": {everything}, "sort": {sort}, "limit": {"4"}}
				if cursor != "" {
					params.Set("cursor", cursor)
				}
				rec, queue := e.orgAt(params)
				if rec.Code != http.StatusOK {
					t.Fatalf("page %d answered %d %q", page, rec.Code, rec.Body)
				}
				for _, r := range queue.Rows {
					joined = append(joined, r.Project.Slug+"/"+keyOf(r))
				}
				if cursor = queue.Next; cursor == "" {
					break
				}
			}
			var want []string
			for _, r := range whole.Rows {
				want = append(want, r.Project.Slug+"/"+keyOf(r))
			}
			if !slices.Equal(joined, want) {
				t.Errorf("by %s the pages of 4 run\n%v\nwant\n%v", sort, joined, want)
			}
			if len(slices.Compact(slices.Sorted(slices.Values(joined)))) != 18 {
				t.Errorf("by %s the pages repeat or skip a finding: %v", sort, joined)
			}
		})
	}
}

// walked reads a queue page after page, limit rows to a page, and returns the rows in the order the pages give them.
func walked(t *testing.T, read func(url.Values) (*httptest.ResponseRecorder, findings.Queue), limit string) []findings.FindingRow {
	t.Helper()
	var out []findings.FindingRow
	params := url.Values{"q": {everything}, "sort": {"file"}, "limit": {limit}}
	for page := 0; page < 30; page++ {
		rec, queue := read(params)
		if rec.Code != http.StatusOK {
			t.Fatalf("page %d of %s answered %d %q", page, limit, rec.Code, rec.Body)
		}
		out = append(out, queue.Rows...)
		if queue.Next == "" {
			return out
		}
		params.Set("cursor", queue.Next)
	}
	t.Fatalf("the pages of %s never end", limit)
	return nil
}

func TestByFileTheQueueAcrossProjectsReadsOneProjectAfterAnother(t *testing.T) {
	// Alpha and beta hold the same paths, each with a finding in both. Beta gets its findings first, so that the order
	// of the projects is their slugs' and not the order they were filled in.
	e := newEnv(t)
	e.AddProject("beta")
	e.upload("beta", fixtureBytes(t, "all-profiles.json"))
	e.upload("alpha", fixtureBytes(t, "all-profiles.json"))

	place := func(a, b findings.FindingRow) int {
		return cmp.Or(strings.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Number, b.Number))
	}
	_, whole := e.orgAt(url.Values{"q": {everything}, "sort": {"file"}, "limit": {"200"}})
	if len(whole.Rows) != 18 || slugsOf(t, whole)["alpha"] != 9 || whole.Rows[0].File == whole.Rows[len(whole.Rows)-1].File {
		t.Fatalf("the queue across projects lists %d findings %v, want nine of each project, in more than one file", len(whole.Rows), slugsOf(t, whole))
	}
	named := func(rows []findings.FindingRow) []string {
		out := make([]string, len(rows))
		for i, r := range rows {
			slug := ""
			if r.Project != nil {
				slug = r.Project.Slug + "/"
			}
			out[i] = slug + keyOf(r)
		}
		return out
	}
	across := named(slices.SortedFunc(slices.Values(whole.Rows), func(a, b findings.FindingRow) int {
		return cmp.Or(strings.Compare(a.Project.Slug, b.Project.Slug), place(a, b))
	}))
	for _, limit := range []string{"1", "2", "200"} {
		if got := named(walked(t, e.orgAt, limit)); !slices.Equal(got, across) {
			t.Errorf("by file the pages of %s run\n%v\nwant\n%v", limit, got, across)
		}
	}

	// A project's own queue is read by path, then line, then number, as before.
	alpha := e.queueSorted(everything, "file")
	own := named(slices.SortedFunc(slices.Values(alpha.Rows), place))
	if got := named(walked(t, e.queueAt, "1")); len(own) != 9 || !slices.Equal(got, own) {
		t.Errorf("by file alpha's pages of 1 run %v, want %v", got, own)
	}
}

// A person of some projects has a queue across those, and every number under it is theirs.
func TestTheQueueCountsTheProjectsHeld(t *testing.T) {
	e := withThreeProjects(t)
	own, _ := e.SignInOn("one", authz.Viewer, "beta")
	team, _ := e.SignInThroughTeam("two", "reviewers", authz.Triager, "alpha")
	e.SetTeamRoleOn("reviewers", authz.Viewer, "gamma")

	for _, row := range []struct {
		name, q              string
		cookie               *http.Cookie
		slugs                map[string]int
		total, runs, discard int
	}{
		{"beta's viewer, everything", everything, own, map[string]int{"beta": 1}, 1, 1, 0},
		{"beta's viewer, alpha by its name", everything + " project:alpha", own, map[string]int{}, 0, 0, 0},
		{"alpha's team, everything", everything, team, map[string]int{"alpha": 9}, 9, 2, 0},
		{"alpha's team, the archived gamma by its name", everything + " project:gamma", team, map[string]int{"gamma": 1}, 1, 1, 0},
		{"the organization's viewer, everything", everything, e.viewer, map[string]int{"alpha": 9, "beta": 1}, 10, 3, 0},
		{"beta's viewer, with the discarded hidden", "status:all judgement:all", own, map[string]int{"beta": 1}, 1, 1, 0},
		{"alpha's team, with the discarded hidden", "status:all judgement:all", team, map[string]int{"alpha": 7}, 9, 2, 2},
	} {
		rec := e.Do(http.MethodGet, "/v1/findings?limit=200&q="+url.QueryEscape(row.q), row.cookie, "")
		if rec.Code != http.StatusOK {
			t.Errorf("%s: answered %d %q", row.name, rec.Code, rec.Body)
			continue
		}
		queue := decoded[findings.Queue](t, rec)
		shown := 0
		for _, n := range row.slugs {
			shown += n
		}
		if got := slugsOf(t, queue); !maps.Equal(got, row.slugs) || queue.Shown != shown || queue.Total != row.total || queue.ReadRuns != row.runs || queue.DiscardedHidden != row.discard {
			t.Errorf("%s: lists %v, says %d of %d, %d runs read and %d discarded hidden, want %v, %d of %d, %d and %d",
				row.name, got, queue.Shown, queue.Total, queue.ReadRuns, queue.DiscardedHidden, row.slugs, shown, row.total, row.runs, row.discard)
		}
	}

	// The findings suppressed in a project they do not hold are not said to be hidden.
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", e.triager, `{"axis":"suppression","value":"suppressed","recheck":"file"}`); rec.Code != http.StatusCreated {
		t.Fatalf("suppressing answered %d %q", rec.Code, rec.Body)
	}
	for name, row := range map[string]struct {
		cookie *http.Cookie
		want   int
	}{"beta's viewer": {own, 0}, "the organization's viewer": {e.viewer, 1}} {
		queue := decoded[findings.Queue](t, e.Do(http.MethodGet, "/v1/findings?limit=200&q="+url.QueryEscape(everything), row.cookie, ""))
		if queue.Hidden.Suppressed != row.want {
			t.Errorf("%s is told of %d suppressed findings hidden, want %d", name, queue.Hidden.Suppressed, row.want)
		}
	}
}

// The word project never says that a project the person does not hold exists.
func TestTheProjectWordOfAHiddenProjectListsNothing(t *testing.T) {
	e := withThreeProjects(t)
	own, _ := e.SignInOn("one", authz.Viewer, "alpha")

	absent := e.Do(http.MethodGet, "/v1/findings?q=project:no-such", own, "")
	for _, slug := range []string{"beta", "gamma"} {
		rec := e.Do(http.MethodGet, "/v1/findings?q=project:"+slug, own, "")
		if rec.Code != http.StatusOK || rec.Code != absent.Code || rec.Body.String() != absent.Body.String() {
			t.Errorf("project:%s answers %d %q, want what a slug no project holds answers: %d %q", slug, rec.Code, rec.Body, absent.Code, absent.Body)
		}
	}
}
