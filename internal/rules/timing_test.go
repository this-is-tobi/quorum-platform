//go:build !race

package rules_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// The race detector slows what it watches by a factor that depends on the machine, so a bound on a time is no bound under
// it: this test is built without it, and run by `make test-perf` and by a job of CI's own (Decision 45).

// The seed of one project of the timing test, which the project's id, its first admin's id, the verdicts of run C and the files its
// coverage lists are given to as settings. The project is in the state a CI job of the default branch finds it in at its 21st run, whose
// rule resolves after 3 complete runs, with all three steps that follow a read registered:
//
//   - 20 runs of CI, pushes to main of the security profile, that reviewed the 69 files of run C whole, but for the files that
//     number 0 in ten, which the 20th run reviewed in part, so that its silence about their findings is no evidence;
//   - 1,000 findings: the 133 that run C finds again, last found in the 20th run, and 867 that no run finds any more, last found in the
//     15th, each in a file run C reviews whole, so that the 21st run resolves every one of the 867 (a tenth of them after the 22nd
//     counting run it has to read back to, since the 20th says nothing of them);
//   - suppressions with a re-check of the row, whose digest is not the row of the run's verdict, on every third finding that run C finds
//     again, which the run lifts, and on a hundred that it does not find, which it leaves; and with a re-check of the file on fifty of
//     those, which the run lists, so that it lifts them as well.
const seed = `
update projects set default_branch = 'main', next_run = 21, next_finding = 1001 where id = current_setting('seed.project')::uuid;

insert into lifecycle_rules (org_id, project_id, resolve_after_runs, updated_by)
values (app_org(), current_setting('seed.project')::uuid, 3, current_setting('seed.admin')::uuid);

insert into runs (org_id, project_id, number, provenance, quorum_version, view, source, profiles, digest, bytes_gz, size_bytes, status,
                  claims, meta, counts, received_at, read_at)
select app_org(), current_setting('seed.project')::uuid, n, 'ci', '0.18.0', 'full', '{"kind": "range"}'::jsonb, '{security}'::text[],
       decode(md5(current_setting('seed.project') || ':' || n::text) || md5(n::text || ':' || current_setting('seed.project')), 'hex'),
       '\x00'::bytea, 2, 'read',
       '{"forge": "github", "host": "github.com", "repository": "example/project", "repositoryId": 74, "workflow": ".github/workflows/quorum.yml",
         "ref": "refs/heads/main", "event": "push", "commit": "3333333333333333333333333333333333333333", "runId": 1234, "runAttempt": 1}'::jsonb,
       '{"version": "0.18.0"}'::jsonb, '{}'::jsonb,
       now() - make_interval(hours => 21 - n), now() - make_interval(hours => 21 - n)
from generate_series(1, 20) as n;

insert into run_files (org_id, run_id, profile, path, status, has_left, has_gap)
select app_org(), r.id, 'security', f.path, case when r.number = 20 and f.i % 10 = 0 then 'partial' else 'reviewed' end, false, false
from runs r
cross join lateral jsonb_array_elements_text(current_setting('seed.files')::jsonb) with ordinality as f(path, i)
where r.project_id = current_setting('seed.project')::uuid;

insert into findings (org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run,
                      first_seen_at, last_seen_at, occurrences)
select app_org(), current_setting('seed.project')::uuid, v.i, v.el ->> 'fingerprint', 'security', v.el ->> 'file', v.el ->> 'category',
       v.el ->> 'function', 18, 20, now() - interval '3 hours', now() - interval '1 hour', 3
from jsonb_array_elements(current_setting('seed.verdicts')::jsonb) with ordinality as v(el, i);

insert into findings (org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run,
                      first_seen_at, last_seen_at, occurrences)
select app_org(), current_setting('seed.project')::uuid, i, 'filler:' || current_setting('seed.project') || ':' || i::text, 'security',
       (select path from jsonb_array_elements_text(current_setting('seed.files')::jsonb) with ordinality as f(path, k) where k = 1 + i % 69),
       'category-' || (i % 12)::text, 'fn' || (i % 40)::text, 1, 15, now() - interval '20 hours', now() - interval '6 hours', 15
from generate_series(134, 1000) as i;

insert into occurrences (org_id, run_id, finding_id, list, position, line, category, rule, summary, kept_votes, total_votes, confidence, function)
select app_org(), r.id, f.id,
       coalesce((select el ->> 'list' from jsonb_array_elements(current_setting('seed.verdicts')::jsonb) with ordinality as v(el, i) where v.i = f.number), 'kept'),
       f.number % 50, 10 + f.number % 200, f.category, 'rule-' || (f.number % 20)::text, 'Finding ' || f.number::text, 3, 3, 'high', f.function
from findings f
join runs r on r.project_id = f.project_id and r.number = f.last_run
where f.project_id = current_setting('seed.project')::uuid;

insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id, created_at, expires_at, trigger, evidence)
select app_org(), f.id, 'suppression', 'suppressed', 'person', current_setting('seed.admin')::uuid, now() - interval '2 hours',
       now() + interval '90 days',
       case when f.number > 133 and f.number % 2 = 0 then '{"recheck": "file"}'::jsonb
            else '{"recheck": "row", "row": "0000000000000000000000000000000000000000000000000000000000000000"}'::jsonb end,
       '{"run": 20}'::jsonb
from findings f
where f.project_id = current_setting('seed.project')::uuid
  and ((f.number <= 133 and f.number % 3 = 0) or f.number between 134 and 233);

analyze runs;
analyze findings;
analyze occurrences;
analyze run_files;
analyze decisions;
`

// verdictOf is what the seed keeps of a verdict of run C: the finding it makes.
type verdictOf struct {
	Fingerprint string  `json:"fingerprint"`
	File        string  `json:"file"`
	Category    string  `json:"category"`
	Function    *string `json:"function"`
	List        string  `json:"list"`
}

// runC is run C's bytes and what the seeds keep of it: the verdicts and the files of its coverage, as the JSON the seeds read.
type runC struct {
	raw, verdicts, files []byte
}

func loadRunC(t *testing.T) runC {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "run-c-size.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Meta struct {
			Profiles map[string]struct {
				Coverage []struct {
					File string `json:"file"`
				} `json:"coverage"`
			} `json:"profiles"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var lists map[string]json.RawMessage
	if err := json.Unmarshal(raw, &lists); err != nil {
		t.Fatal(err)
	}
	var verdicts []verdictOf
	for _, list := range []string{"kept", "unreviewed", "discarded"} {
		var of []verdictOf
		if err := json.Unmarshal(lists[list], &of); err != nil {
			t.Fatal(err)
		}
		for i := range of {
			of[i].List = list
		}
		verdicts = append(verdicts, of...)
	}
	if len(verdicts) != 133 {
		t.Fatalf("run C holds %d verdicts, want the 133 the seed is made for", len(verdicts))
	}
	var files []string
	for _, c := range doc.Meta.Profiles["security"].Coverage {
		files = append(files, c.File)
	}
	if len(files) != 69 {
		t.Fatalf("run C lists %d files, want the 69 the seed is made for", len(files))
	}
	for _, v := range verdicts {
		if !slices.Contains(files, v.File) {
			t.Fatalf("run C finds %s in %s, which its coverage does not list", v.Fingerprint, v.File)
		}
	}
	verdictsJSON, err := json.Marshal(verdicts)
	if err != nil {
		t.Fatal(err)
	}
	filesJSON, err := json.Marshal(files)
	if err != nil {
		t.Fatal(err)
	}
	return runC{raw: raw, verdicts: verdictsJSON, files: filesJSON}
}

// seeded is a platform with a project for each submission, each in the state the seed makes of it.
func (c runC) seeded(t *testing.T, name, state string, submissions int) (*ciEnv, []string) {
	t.Helper()
	e := newCIEnv(t)
	slugs := make([]string, submissions)
	ids := make([]uuid.UUID, submissions)
	for i := range slugs {
		slugs[i] = fmt.Sprintf("%s-%02d", name, i)
		ids[i] = e.AddProject(slugs[i])
		e.trustTheForge(slugs[i])
	}
	started := time.Now()
	for _, id := range ids {
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec("select set_config('seed.project', $1, true), set_config('seed.admin', $2, true), set_config('seed.verdicts', $3, true), set_config('seed.files', $4, true)",
				id.String(), e.adminPerson.ID.String(), string(c.verdicts), string(c.files))
			o.Exec(state)
		})
	}
	t.Logf("the seed of %d projects of 1000 findings took %v", submissions, time.Since(started))
	return e, slugs
}

// submitted is the time each project took to read run C, sorted, each project having its own, so that each submission is the next run
// of a project in the same state. A submission that is not read is an error.
func (c runC) submitted(t *testing.T, e *ciEnv, slugs []string) []time.Duration {
	t.Helper()
	took := make([]time.Duration, len(slugs))
	for i, slug := range slugs {
		token := e.exchangeFor(slug, nil)
		begun := time.Now()
		rec := e.postTo(slug, token, c.raw)
		took[i] = time.Since(begun)
		if rec.Code != http.StatusCreated {
			t.Fatalf("submission %d answered %d %q, want 201", i+1, rec.Code, rec.Body)
		}
	}
	slices.Sort(took)
	return took
}

// p95Of is the 95th percentile of the sorted times, by the nearest rank: the 19th of 20.
func p95Of(took []time.Duration) time.Duration {
	return took[len(took)*95/100-1]
}

func TestIngestOfRunCSizeWithARuleTakesUnderTwoSecondsAtP95(t *testing.T) {
	const (
		submissions = 20
		bound       = 2 * time.Second
		findings    = 1000
		// What the 21st run does to each project: it resolves each of the findings it does not find, and lifts the suppressions
		// whose row it changed (every third finding it finds again) and whose file it lists (fifty).
		resolved = findings - 133
		lifted   = 44 + 50
	)
	c := loadRunC(t)
	e, slugs := c.seeded(t, "size", seed, submissions)

	// Each submission is into a project of its own, so that each is the 21st run of a project in the same state: a rule of 3 that
	// resolves 867 findings, and lifts 94 suppressions, in the transaction that reads the run.
	took := c.submitted(t, e, slugs)
	p95 := p95Of(took)
	t.Logf("%d submissions of run C's size, each the 21st run of a project of %d findings with a rule of 3: median %v, p95 %v, slowest %v",
		submissions, findings, took[submissions/2], p95, took[submissions-1])
	if p95 >= bound {
		t.Errorf("the 95th percentile of %d submissions is %v, want under %v", submissions, p95, bound)
	}

	// The timing is of the rule at work only if it did: every project resolved the findings the run does not find, and lifted the
	// suppressions the run fired.
	var byRule, byRecheck, found int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&byRule}, "select count(*)::int from decisions where decider_type = 'rule' and axis = 'lifecycle' and value = 'resolved'")
		o.Scan([]any{&byRecheck}, "select count(*)::int from decisions where decider_type = 'rule' and axis = 'suppression' and value = 'none'")
		o.Scan([]any{&found}, "select count(*)::int from occurrences o join runs r on r.id = o.run_id where r.number = 21")
	})
	if byRule != submissions*resolved {
		t.Errorf("the rule resolved %d findings, want %d: %d in each of %d projects", byRule, submissions*resolved, resolved, submissions)
	}
	if byRecheck != submissions*lifted {
		t.Errorf("the re-checks lifted %d suppressions, want %d: %d in each of %d projects", byRecheck, submissions*lifted, lifted, submissions)
	}
	if found != submissions*133 {
		t.Errorf("the 21st runs hold %d occurrences, want %d", found, submissions*133)
	}
}

// The seed of a project whose rule of 3 has a long way to read back, at its 701st run: 700 runs of CI, pushes to main of the security
// profile, which reviewed a file of run C whole in about one run in ten ((run + the file's place) divisible by 10) and left it in part
// in the others, where their silence about its findings is no evidence; but for three files, the 23rd, the 46th and the 69th, that
// they never reviewed whole, so that a finding of those has no absence to count and the rule reads back to the run that found it.
// The 133 findings that run C finds again were found in the 700th run, and the 867 others in the first and never since.
const longSeed = `
update projects set default_branch = 'main', next_run = 701, next_finding = 1001 where id = current_setting('seed.project')::uuid;

insert into lifecycle_rules (org_id, project_id, resolve_after_runs, updated_by)
values (app_org(), current_setting('seed.project')::uuid, 3, current_setting('seed.admin')::uuid);

insert into runs (org_id, project_id, number, provenance, quorum_version, view, source, profiles, digest, bytes_gz, size_bytes, status,
                  claims, meta, counts, received_at, read_at)
select app_org(), current_setting('seed.project')::uuid, n, 'ci', '0.18.0', 'full', '{"kind": "range"}'::jsonb, '{security}'::text[],
       decode(md5(current_setting('seed.project') || ':' || n::text) || md5(n::text || ':' || current_setting('seed.project')), 'hex'),
       '\x00'::bytea, 2, 'read',
       '{"forge": "github", "host": "github.com", "repository": "example/project", "repositoryId": 74, "workflow": ".github/workflows/quorum.yml",
         "ref": "refs/heads/main", "event": "push", "commit": "3333333333333333333333333333333333333333", "runId": 1234, "runAttempt": 1}'::jsonb,
       '{"version": "0.18.0"}'::jsonb, '{}'::jsonb,
       now() - make_interval(hours => 701 - n), now() - make_interval(hours => 701 - n)
from generate_series(1, 700) as n;

insert into run_files (org_id, run_id, profile, path, status, has_left, has_gap)
select app_org(), r.id, 'security', f.path, case when f.i % 23 <> 0 and (r.number + f.i) % 10 = 0 then 'reviewed' else 'partial' end, false, false
from runs r
cross join lateral jsonb_array_elements_text(current_setting('seed.files')::jsonb) with ordinality as f(path, i)
where r.project_id = current_setting('seed.project')::uuid;

insert into findings (org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run,
                      first_seen_at, last_seen_at, occurrences)
select app_org(), current_setting('seed.project')::uuid, v.i, v.el ->> 'fingerprint', 'security', v.el ->> 'file', v.el ->> 'category',
       v.el ->> 'function', 698, 700, now() - interval '3 hours', now() - interval '1 hour', 3
from jsonb_array_elements(current_setting('seed.verdicts')::jsonb) with ordinality as v(el, i);

insert into findings (org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run,
                      first_seen_at, last_seen_at, occurrences)
select app_org(), current_setting('seed.project')::uuid, i, 'filler:' || current_setting('seed.project') || ':' || i::text, 'security',
       (select path from jsonb_array_elements_text(current_setting('seed.files')::jsonb) with ordinality as f(path, k) where k = 1 + i % 69),
       'category-' || (i % 12)::text, 'fn' || (i % 40)::text, 1, 1, now() - interval '700 hours', now() - interval '700 hours', 1
from generate_series(134, 1000) as i;

insert into occurrences (org_id, run_id, finding_id, list, position, line, category, rule, summary, kept_votes, total_votes, confidence, function)
select app_org(), r.id, f.id,
       coalesce((select el ->> 'list' from jsonb_array_elements(current_setting('seed.verdicts')::jsonb) with ordinality as v(el, i) where v.i = f.number), 'kept'),
       f.number % 50, 10 + f.number % 200, f.category, 'rule-' || (f.number % 20)::text, 'Finding ' || f.number::text, 3, 3, 'high', f.function
from findings f
join runs r on r.project_id = f.project_id and r.number = f.last_run
where f.project_id = current_setting('seed.project')::uuid;

analyze runs;
analyze findings;
analyze occurrences;
analyze run_files;
`

func TestIngestOfRunCSizeAfterALongWalkWithARuleTakesUnderTwoSecondsAtP95(t *testing.T) {
	const (
		submissions = 20
		bound       = 2 * time.Second
	)
	// The fillers that run C reviews whole and an earlier run did, in two runs besides it, within the 700: those of every file but the
	// three the earlier runs never reviewed whole. The others are left as they are, after a walk back to the run that found them.
	resolved, walking := 0, 0
	for i := 134; i <= 1000; i++ {
		if (1+i%69)%23 == 0 {
			walking++
		} else {
			resolved++
		}
	}
	c := loadRunC(t)
	e, slugs := c.seeded(t, "walk", longSeed, submissions)

	took := c.submitted(t, e, slugs)
	p95 := p95Of(took)
	t.Logf("%d submissions of run C's size, each the 701st run of a project of 1000 findings with a rule of 3, %d of them to read back through 700 runs for: median %v, p95 %v, slowest %v",
		submissions, walking, took[submissions/2], p95, took[submissions-1])
	if p95 >= bound {
		t.Errorf("the 95th percentile of %d submissions is %v, want under %v", submissions, p95, bound)
	}

	var byRule, found int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&byRule}, "select count(*)::int from decisions where decider_type = 'rule' and axis = 'lifecycle' and value = 'resolved'")
		o.Scan([]any{&found}, "select count(*)::int from occurrences o join runs r on r.id = o.run_id where r.number = 701")
	})
	if byRule != submissions*resolved {
		t.Errorf("the rule resolved %d findings, want %d: %d in each of %d projects, and none of the %d that no earlier run reviewed whole", byRule, submissions*resolved, resolved, submissions, walking)
	}
	if found != submissions*133 {
		t.Errorf("the 701st runs hold %d occurrences, want %d", found, submissions*133)
	}
}
