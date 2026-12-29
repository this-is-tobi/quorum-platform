//go:build !race

package stats_test

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// capBound is the bound of a request at an API's maximum. The pages' budget is 200 ms (Decision 13) for the calls
// they make, at the sizes they ask for; a request at the maximum is not one a page makes, and is bounded all the same,
// at twice that, so that a query growing faster than what it reads fails here, while a runner of two vCPUs does not.
const capBound = 400 * time.Millisecond

// The race detector slows what it watches by a factor that depends on the machine, so a bound on a time is no
// bound under it: this test is built without it, and run by `make test-perf` and by a job of CI's own.

// pullRequestClaims are the claims of a CI job of a pull request, in the shape the token service keeps with a run.
const pullRequestClaims = `{"forge": "github", "host": "github.com", "repository": "example/project", "repositoryId": 74,
	"workflow": ".github/workflows/quorum.yml", "ref": "refs/pull/231/merge", "event": "pull_request", "pullRequest": 231,
	"commit": "3333333333333333333333333333333333333333", "runId": 1234, "runAttempt": 1}`

func TestStatsAnswerWithinTheirBoundsAt1000FindingsAnd100Runs(t *testing.T) {
	const (
		warm     = 3
		calls    = 40
		bound    = 200 * time.Millisecond
		seedBand = 15 * time.Second
	)
	seed, err := os.ReadFile("testdata/seed.sql")
	if err != nil {
		t.Fatal(err)
	}
	clock := platformtest.NewClockWithNanoseconds()
	p := platformtest.New(t, platformtest.Options{Clock: clock.Now})
	for _, slug := range []string{"acme-payments", "ledger-core", "mobile-app", "docs-site"} {
		p.AddProject(slug)
	}
	started := time.Now()
	p.AsOwner(func(o platformtest.Owner) {
		o.Exec("select set_config('seed.now', $1, true)", clock.Now().UTC().Format(time.RFC3339Nano))
		o.Exec(string(seed))
		// The newest run of acme-payments is a pull request's, as the token service keeps a CI job's claims with a run.
		o.Exec("update runs set provenance = 'ci', claims = $1::jsonb where number = 100 and project_id = (select id from projects where slug = 'acme-payments')", pullRequestClaims)
		// Finding 500 of acme-payments may be finding 400, which an edit moved: the one proposal the finding's page and its answers read.
		o.Exec(`insert into match_proposals (org_id, project_id, finding_id, candidate_id, run_id)
			select app_org(), n.project_id, n.id, c.id, r.id
			from findings n
			join findings c on c.project_id = n.project_id and c.number = 400
			join runs r on r.project_id = n.project_id and r.number = n.first_run
			where n.number = 500 and n.project_id = (select id from projects where slug = 'acme-payments')`)
	})
	seeded := time.Since(started)
	t.Logf("the seed took %v", seeded)
	if seeded >= seedBand {
		t.Errorf("the seed took %v, want under %v", seeded, seedBand)
	}
	var findings, occurrences, runs int
	p.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&findings, &occurrences, &runs}, "select (select count(*) from findings), (select count(*) from occurrences), (select count(*) from runs)")
	})
	t.Logf("the seed holds %d runs, %d findings and %d occurrences", runs, findings, occurrences)
	if runs != 130 || findings != 1150 {
		t.Fatalf("the seed holds %d runs and %d findings, want 130 and 1150", runs, findings)
	}

	// The queue, the dashboards and the graphs read the aliases of a finding and the suppressions that hold: the timing is of those paths
	// only if the seed holds aliases that most of the runs found, which is an alias with an occurrence in 60 runs or more and not an
	// alias alone, and suppressions of both re-checks.
	var aliases, fewest, byRow, byFile int
	p.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&aliases, &fewest}, `select count(*), coalesce(min(n), 0) from (
			select count(o.id) as n from findings a left join occurrences o on o.finding_id = a.id where a.merged_into is not null group by a.id) x`)
		o.Scan([]any{&byRow, &byFile}, `select count(*) filter (where trigger ->> 'recheck' = 'row'), count(*) filter (where trigger ->> 'recheck' = 'file')
			from decisions where axis = 'suppression'`)
	})
	t.Logf("the seed holds %d aliases, the fewest with an occurrence in %d runs, and suppressions of %d rows and %d files", aliases, fewest, byRow, byFile)
	if aliases < 20 || fewest < 60 || byRow != 50 || byFile != 50 {
		t.Fatalf("the seed holds %d aliases, the fewest with %d occurrences, and %d suppressions of a row and %d of a file, want 20 or more aliases of 60 occurrences or more, and 50 of each", aliases, fewest, byRow, byFile)
	}
	admin, _ := p.SignIn("ada", authz.Admin)
	// A person of two of the four projects, through a team: what they read is narrowed to those.
	member, _ := p.SignInThroughTeam("mo", "payments", authz.Viewer, "acme-payments")
	p.SetTeamRoleOn("payments", authz.Viewer, "ledger-core")
	// Both answered every finding of acme-payments blind, which is the most a project's labels are counted from.
	var answers int
	p.AsOwner(func(o platformtest.Owner) {
		o.Exec(`insert into label_answers (org_id, finding_id, occurrence_id, person_id, stage, answer)
			select f.org_id, f.id, o.id, who.id, 'blind', case when f.number % 3 = 0 then 'false' else 'true' end
			from findings f
			join lateral (select id from occurrences where finding_id = f.id limit 1) o on true
			cross join (select id from principals where subject in ('ada', 'mo')) who
			where f.project_id = (select id from projects where slug = 'acme-payments')`)
		o.Exec("analyze label_answers")
		o.Scan([]any{&answers}, "select count(*) from label_answers")
	})
	if answers != 2000 {
		t.Fatalf("the two people gave %d answers, want 2,000, one of each finding of acme-payments", answers)
	}

	// The dashboard of acme-payments draws the change line of a pull request's run, which costs the findings the run made and the
	// open ones it did not see: the timing is of that path only if the project has such a run, so that the test says it has.
	var dashboard struct {
		Summary struct {
			Change *struct {
				Run         int `json:"run"`
				PullRequest int `json:"pullRequest"`
			} `json:"change"`
		} `json:"summary"`
	}
	if rec := p.Do(http.MethodGet, "/v1/projects/acme-payments", admin, ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &dashboard) != nil {
		t.Fatalf("the dashboard of acme-payments answered %d %q", rec.Code, rec.Body)
	}
	if change := dashboard.Summary.Change; change == nil || change.Run != 100 || change.PullRequest != 231 {
		t.Fatalf("the dashboard's change line is %+v, want run 100 of pull request 231: the seed holds a pull request's run, so that the timing reaches the change line's path", change)
	}

	// The proposals of finding 500 cost the findings on both of its sides: the timing is of that path only if the finding has a proposal,
	// so that the test says it has.
	var proposals struct {
		Proposals []json.RawMessage `json:"proposals"`
	}
	if rec := p.Do(http.MethodGet, "/v1/projects/acme-payments/findings/500/proposals", admin, ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &proposals) != nil || len(proposals.Proposals) != 1 {
		t.Fatalf("the proposals of finding 500 answered %d %q, want the one the seed holds", rec.Code, rec.Body)
	}

	// The calls at an API's maximum, which have capBound in place of the pages' bound.
	atTheCap := []string{
		"/v1/stats/runs?project=acme-payments&last=100",
		"/v1/stats/judgement-time?weeks=52",
		"/v1/projects/acme-payments/runs?limit=200",
	}
	paths := []string{
		"/v1/stats/summary",
		"/v1/stats/open?by=project",
		"/v1/stats/open?by=profile&project=acme-payments",
		"/v1/stats/open?by=folder&project=acme-payments",
		"/v1/stats/runs?project=acme-payments",
		// The caps of the two aggregates a person can widen: the runs a graph draws, and the weeks of judgements; and the
		// runs page's list, at the most runs a page holds.
		atTheCap[0],
		atTheCap[1],
		atTheCap[2],
		"/v1/stats/age",
		"/v1/stats/age?project=acme-payments",
		"/v1/stats/judgement-time",
		"/v1/stats/judgement-time?project=acme-payments",
		"/v1/stats/held?project=acme-payments&by=agreement",
		"/v1/stats/held?project=acme-payments&by=level",
		"/v1/stats/held?project=acme-payments&by=profile",
		"/v1/attention",
		"/v1/attention?project=acme-payments",
		"/v1/stats/proposals",
		"/v1/stats/proposals?project=acme-payments",
		"/v1/projects",
		"/v1/projects/acme-payments",
		"/v1/projects/acme-payments/runs",
		// The queue, over the 1,000 findings of a project and the 1,150 of the organization, in each order, with a finding's place in it.
		"/v1/projects/acme-payments/findings?q=status%3Aall+judgement%3Aall&sort=level&limit=200",
		"/v1/projects/acme-payments/findings?q=status%3Aall+judgement%3Aall&sort=first-seen&limit=200",
		"/v1/projects/acme-payments/findings?q=status%3Aall+judgement%3Aall&sort=file&limit=200",
		// A folder's findings, which the dashboard lists: every file of the seed sits in src.
		"/v1/projects/acme-payments/findings?q=status%3Aopen+judgement%3Aall+folder%3Asrc&sort=file&limit=200",
		"/v1/projects/acme-payments/findings/500?q=status%3Aall+judgement%3Aall&sort=last-seen",
		"/v1/projects/acme-payments/findings/500?q=status%3Aopen+judgement%3Aundecided&sort=file",
		"/v1/projects/acme-payments/findings/500/proposals",
		"/v1/projects/acme-payments/labels",
		"/v1/projects/acme-payments/audit-queue",
		// The queue with the suppressed findings in it, and the page of a canonical finding, whose last occurrence is its alias's.
		"/v1/projects/acme-payments/findings?q=status%3Aall+judgement%3Aall+suppression%3Aall&sort=level&limit=200",
		"/v1/projects/acme-payments/findings?q=status%3Aall+judgement%3Aall+suppression%3Asuppressed&sort=level&limit=200",
		"/v1/projects/acme-payments/findings/907?q=status%3Aall+judgement%3Aall&sort=last-seen",
		"/v1/projects/acme-payments/findings/810?q=status%3Aall+judgement%3Aall+suppression%3Aall&sort=last-seen",
		"/v1/findings?q=status%3Aall+judgement%3Aall&sort=level&limit=200",
		"/v1/findings?q=status%3Aall+judgement%3Aall&sort=file&limit=200",
	}
	// The routes a role on some projects narrows are those that span projects: one project's own cost whoever reads it the same.
	spanning := slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return strings.HasPrefix(path, "/v1/projects/") })
	for _, reader := range []struct {
		name   string
		cookie *http.Cookie
		paths  []string
	}{{"the organization's admin", admin, paths}, {"a member of two projects", member, spanning}} {
		for _, path := range reader.paths {
			for range warm {
				if rec := p.Do(http.MethodGet, path, reader.cookie, ""); rec.Code != http.StatusOK {
					t.Fatalf("%s: GET %s answered %d %q", reader.name, path, rec.Code, rec.Body)
				}
			}
			took := make([]time.Duration, calls)
			for i := range took {
				began := time.Now()
				rec := p.Do(http.MethodGet, path, reader.cookie, "")
				took[i] = time.Since(began)
				if rec.Code != http.StatusOK {
					t.Fatalf("%s: GET %s answered %d %q", reader.name, path, rec.Code, rec.Body)
				}
			}
			slices.Sort(took)
			// The 95th percentile of 40 samples, by the nearest rank: the 38th.
			p95 := took[calls*95/100-1]
			t.Logf("%s, %s: median %v, p95 %v", reader.name, path, took[calls/2], p95)
			limit := bound
			if slices.Contains(atTheCap, path) {
				limit = capBound
			}
			if p95 >= limit {
				t.Errorf("%s, %s: the 95th percentile is %v, want under %v", reader.name, path, p95, limit)
			}
		}
	}
}
