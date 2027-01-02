package rules_test

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// allProfiles is the fixture that holds a finding of each of six profiles, one of them a scanner's, and the coverage of their files.
func allProfiles(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", "all-profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func objectAt(v any, keys ...string) map[string]any {
	for _, key := range keys {
		v = v.(map[string]any)[key]
	}
	return v.(map[string]any)
}

// coverageOf sets what a profile reviewed: its files, each with the status, and no range left.
func coverageOf(d map[string]any, profile string, entries ...map[string]any) {
	list := make([]any, len(entries))
	for i, entry := range entries {
		list[i] = entry
	}
	objectAt(d, "meta", "profiles", profile)["coverage"] = list
}

func reviewing(file, status string) map[string]any {
	entry := map[string]any{"file": file, "status": status}
	if status == "unreviewed" || status == "partial" {
		entry["reason"] = "token-cap"
	}
	return entry
}

// coverageRow is a row of coverage with the reason it holds, for rows to be compared by what they say and not by where it is kept.
type coverageRow struct {
	Run                   int32
	Profile, Path, Status string
	Reason                string
	HasLeft, HasGap       bool
	GapReason             string
}

func flat(row db.RunCoverageRow) coverageRow {
	reason := ""
	if row.Reason != nil {
		reason = *row.Reason
	}
	return coverageRow{row.Run, row.Profile, row.Path, row.Status, reason, row.HasLeft, row.HasGap, row.GapReason}
}

// absenceKey is a finding's silence in a run, by the finding's number: one for each run that holds no verdict of the finding.
type absenceKey struct {
	run     int32
	finding int
}

// TestTheRulesAbsencesAreWhatTheGraphsAndTheHistoriesRead holds RuleAbsences and RuleCoverage, which the rule's walk reads for the
// findings that wait, to the answer of RunAbsences and RunCoverage, which the graphs read for every finding, and of each finding's own
// history (ingest.HistoryItemOf), for the findings named, aliases included: a finding found through its alias is found, and an alias
// is no finding to be absent from a run.
func TestTheRulesAbsencesAreWhatTheGraphsAndTheHistoriesRead(t *testing.T) {
	e := newEnv(t)
	upload := func(n int, doc map[string]any) {
		objectAt(doc, "meta")["durationMs"] = float64(n)
		body, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		e.upload(body)
	}
	listOf := func(doc map[string]any, key string) []any { return doc[key].([]any) }

	// Run 1 finds the nine findings of the fixture, among them the code-review profile's kept one and its discarded one, which a
	// person then confirmed are one finding: the discarded one is an alias of the kept one.
	upload(1, allProfiles(t))
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set merged_into = (select id from findings where fingerprint = '2b3c4d5e6f708192:1'), merged_at = now()
			where fingerprint = '8192031425364758:1'`)
	})

	// Run 2 ran the code-review profile alone, which reviewed the handler whole and found nothing: no other profile ran.
	only := fixture(t)
	only["kept"] = []any{}
	upload(2, only)

	// Run 3 finds the alias alone, and reviews the files whole but for one the security profile excluded, and one a gap of the profile
	// names.
	aliasOnly := allProfiles(t)
	aliasOnly["kept"], aliasOnly["unreviewed"] = []any{}, []any{}
	aliasOnly["discarded"] = []any{listOf(aliasOnly, "discarded")[1]}
	coverageOf(aliasOnly, "security", reviewing("src/db/query.ts", "excluded"), reviewing("src/config/loader.ts", "reviewed"), reviewing("src/net/fetch.ts", "reviewed"))
	upload(3, aliasOnly)

	// Run 4 finds nothing, and says nothing that counts of most of what it did not find: the scanner's report was not read, the best
	// practices profile has a gap that names no file, the performance profile asked nothing, a file was reviewed in part and another
	// left unreviewed, and the team style profile lists none.
	silent := allProfiles(t)
	silent["kept"], silent["discarded"], silent["unreviewed"] = []any{}, []any{}, []any{}
	objectAt(silent, "meta", "context")["reports"] = []any{}
	objectAt(silent, "meta")["incomplete"] = []any{map[string]any{"profile": "best-practices", "reason": "token-cap", "detail": "the profile ran out of tokens"}}
	objectAt(silent, "meta", "profiles", "performance")["asksNothing"] = true
	coverageOf(silent, "security", reviewing("src/db/query.ts", "unreviewed"), reviewing("src/config/loader.ts", "reviewed"), reviewing("src/net/fetch.ts", "partial"))
	coverageOf(silent, "team-style")
	upload(4, silent)
	runs := []int32{1, 2, 3, 4}

	type finding struct {
		id            uuid.UUID
		profile, file string
		merged        bool
	}
	byNumber := map[int]finding{}
	numbers := map[uuid.UUID]int{}
	e.AsOwner(func(o platformtest.Owner) {
		for number := 1; number <= 9; number++ {
			var f finding
			o.Scan([]any{&f.id, &f.profile, &f.file, &f.merged}, "select id, profile, file, merged_into is not null from findings where number = $1", number)
			byNumber[number] = f
			numbers[f.id] = number
		}
	})
	var project uuid.UUID
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&project}, "select id from projects where slug = 'alpha'") })

	// A subset of the findings, named as the rule names the ones that wait: by id.
	idsOf := func(numbers ...int) []uuid.UUID {
		ids := make([]uuid.UUID, len(numbers))
		for i, number := range numbers {
			ids[i] = byNumber[number].id
		}
		return ids
	}
	var all []int
	for number := 1; number <= 9; number++ {
		all = append(all, number)
	}
	subsets := []struct {
		name    string
		numbers []int
	}{
		{"every finding, the alias too", all},
		{"some of them", []int{1, 2, 7, 9}},
		{"the finding that has an alias", []int{2}},
		{"the alias alone", []int{8}},
		{"a scanner's finding", []int{7}},
		{"none", nil},
	}

	var rulesSilences = map[ingest.HistoryItem]bool{}
	err := e.Store.WithOrgRead(context.Background(), func(q *db.Queries) error {
		ctx := context.Background()
		everyAbsence, err := q.RunAbsences(ctx, db.RunAbsencesParams{ProjectID: project, Runs: runs})
		if err != nil {
			return err
		}
		everyCoverage, err := q.RunCoverage(ctx, db.RunCoverageParams{ProjectID: project, Runs: runs})
		if err != nil {
			return err
		}
		for _, subset := range subsets {
			t.Run(subset.name, func(t *testing.T) {
				ids := idsOf(subset.numbers...)
				named := map[uuid.UUID]finding{}
				for _, number := range subset.numbers {
					named[byNumber[number].id] = byNumber[number]
				}

				rows, err := q.RuleAbsences(ctx, db.RuleAbsencesParams{ProjectID: project, Runs: runs, Findings: ids})
				if err != nil {
					t.Fatal(err)
				}
				coverage, err := q.RuleCoverage(ctx, db.RuleCoverageParams{ProjectID: project, Runs: runs, Findings: ids})
				if err != nil {
					t.Fatal(err)
				}

				// The answer is RunAbsences' and RunCoverage's for the findings named, row for row.
				var wantRows []db.RunAbsencesRow
				for _, row := range everyAbsence {
					if _, ok := named[row.Finding]; ok {
						wantRows = append(wantRows, row)
					}
				}
				got := make([]db.RunAbsencesRow, len(rows))
				for i, row := range rows {
					got[i] = db.RunAbsencesRow(row)
				}
				order := func(a, b db.RunAbsencesRow) int {
					return cmp.Or(cmp.Compare(a.Run, b.Run), slices.Compare(a.Finding[:], b.Finding[:]))
				}
				slices.SortFunc(wantRows, order)
				slices.SortFunc(got, order)
				if !slices.Equal(got, wantRows) {
					t.Errorf("RuleAbsences gives %d rows %+v, want RunAbsences' %d for these findings: %+v", len(got), got, len(wantRows), wantRows)
				}

				var wantCoverage []coverageRow
				for _, row := range everyCoverage {
					for _, f := range named {
						if f.profile == row.Profile && f.file == row.Path {
							wantCoverage = append(wantCoverage, flat(row))
							break
						}
					}
				}
				gotCoverage := make([]db.RunCoverageRow, len(coverage))
				var flatCoverage []coverageRow
				for i, row := range coverage {
					gotCoverage[i] = db.RunCoverageRow(row)
					flatCoverage = append(flatCoverage, flat(gotCoverage[i]))
				}
				byCoverage := func(a, b coverageRow) int {
					return cmp.Or(cmp.Compare(a.Run, b.Run), cmp.Compare(a.Profile, b.Profile), cmp.Compare(a.Path, b.Path))
				}
				slices.SortFunc(wantCoverage, byCoverage)
				slices.SortFunc(flatCoverage, byCoverage)
				if !slices.Equal(flatCoverage, wantCoverage) {
					t.Errorf("RuleCoverage gives %+v, want RunCoverage's rows of these findings' files: %+v", flatCoverage, wantCoverage)
				}

				// What the rule reads of each silence is what the finding's own history says of the run.
				type coverageKey struct {
					run           int32
					profile, path string
				}
				byFile := map[coverageKey]*db.RunCoverageRow{}
				for i, c := range gotCoverage {
					byFile[coverageKey{c.Run, c.Profile, c.Path}] = &gotCoverage[i]
				}
				read := map[absenceKey]ingest.HistoryItem{}
				for _, row := range got {
					read[absenceKey{row.Run, numbers[row.Finding]}] = ingest.AbsenceOf(row, byFile[coverageKey{row.Run, row.Profile, row.File}])
				}
				history := map[absenceKey]ingest.HistoryItem{}
				for _, f := range named {
					if f.merged {
						continue
					}
					items, err := q.FindingHistory(ctx, f.id)
					if err != nil {
						t.Fatal(err)
					}
					for _, item := range items {
						if said := ingest.HistoryItemOf(item); said.State != ingest.StateFound {
							history[absenceKey{item.Run, numbers[f.id]}] = said
						}
					}
				}
				if !maps.Equal(read, history) {
					t.Errorf("the rule reads %+v of the silences, the findings' histories say %+v", read, history)
				}
				for _, item := range read {
					rulesSilences[item] = true
				}
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// The test proves something only if the runs say all of it: a run that reviewed a file whole, and each reason a silence is no
	// evidence for, are among what was compared.
	whys := map[string]bool{}
	for item := range rulesSilences {
		whys[item.Why] = true
	}
	for _, why := range []string{"", ingest.WhyExcluded, ingest.WhyPartial, ingest.WhyUnreviewed, ingest.WhyGap, ingest.WhyAbsent, ingest.WhyUnasked, ingest.WhyProfileGap, ingest.WhyNoReport} {
		if !whys[why] {
			t.Errorf("no silence of the runs is %q: the test compares nothing of it, whys are %v", why, slices.Sorted(maps.Keys(whys)))
		}
	}
}

// The findings a run is silent about are told by the occurrences it does not hold, of theirs and of their aliases'. Looked up
// alias by alias, the read does not go through every occurrence of the run for each finding that waits.
func TestTheRuleReadsTheOccurrencesOfARunOnce(t *testing.T) {
	const each = 500
	tx := dbtest.New(t).Unanalyzed(t)
	project, _ := dbtest.Reviewed(t, tx, dbtest.Findings{Both: each, Gone: each})
	rows, err := tx.Query(context.Background(), "select id from findings where number > $1", each)
	if err != nil {
		t.Fatal(err)
	}
	gone, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		t.Fatal(err)
	}

	var absences []db.RuleAbsencesRow
	visited := dbtest.Visited(t, tx, func(q *db.Queries) (err error) {
		absences, err = q.RuleAbsences(context.Background(), db.RuleAbsencesParams{ProjectID: project, Runs: []int32{2}, Findings: gone})
		return err
	})

	if len(absences) != each {
		t.Errorf("the run is silent about %d findings, want the %d it did not find", len(absences), each)
	}
	if visited["occurrences"] > 4*2*each {
		t.Errorf("the read visited %d rows of occurrences for a run of %d, want at most four for each of the %d findings", visited["occurrences"], each, 2*each)
	}
}

// A run that holds an occurrence of a finding's alias found the finding. The aliases of the findings named are read once:
// on rows never analyzed, the planner reaches one finding's aliases through every finding of the organization, so that a read
// of them for each finding that waits, or for each run of the walk's chunk, goes through them all as many times.
func TestTheRuleReadsTheAliasesOfTheFindingsOnce(t *testing.T) {
	const each, later = 500, 20
	tx := dbtest.New(t).Unanalyzed(t)
	project, _ := dbtest.Reviewed(t, tx, dbtest.Findings{Gone: 2 * each, Made: each})
	// The code of the first half of the gone findings moved: each takes as its alias the finding the second run made of it.
	if _, err := tx.Exec(context.Background(), `update findings a set merged_into = f.id from findings f
		where a.number > $1 and f.number = a.number - $1`, 2*each); err != nil {
		t.Fatal(err)
	}
	// The runs after the second hold nothing, so that every gone finding waits in each of them.
	if _, err := tx.Exec(context.Background(), `insert into runs (org_id, project_id, number, provenance, quorum_version, source,
			profiles, digest, bytes_gz, size_bytes, status)
		select app_org(), $1, n, 'ci', '0.18.0', '{"kind": "range"}', '{security}', sha256(n::text::bytea), '\x00', 1, 'read'
		from generate_series(3, 2 + $2::int) n`, project, later); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(context.Background(), "select id from findings where number <= $1", 2*each)
	if err != nil {
		t.Fatal(err)
	}
	gone, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		t.Fatal(err)
	}
	var runs []int32
	for number := int32(2); number <= 2+later; number++ {
		runs = append(runs, number)
	}

	var absences []db.RuleAbsencesRow
	visited := dbtest.Visited(t, tx, func(q *db.Queries) (err error) {
		absences, err = q.RuleAbsences(context.Background(), db.RuleAbsencesParams{ProjectID: project, Runs: runs, Findings: gone})
		return err
	})

	if want := each + later*2*each; len(absences) != want {
		t.Errorf("the runs are silent %d times, want %d: the second about the half it found by no alias, the later ones about all", len(absences), want)
	}
	read := visited["findings"] + visited["findings_by_first_seen"] + visited["findings_by_merged_into"]
	if read > 8*3*each {
		t.Errorf("the read went through %d rows and entries of findings for %d findings, want at most eight each", read, 3*each)
	}
	// The pairs and the aliases found are matched in one pass of each: a join that loops one for the other compares them all.
	if pairs := (later + 1) * 2 * each; visited[dbtest.JoinFilter] > 2*pairs {
		t.Errorf("the read compared and left out %d rows for %d pairs of a finding and a run, want at most two each", visited[dbtest.JoinFilter], pairs)
	}
}

// The coverage a run has of the findings' files is matched with those files in one pass of each, and no file of the run is
// compared with each of them.
func TestTheRuleReadsTheCoverageOfAFileOnce(t *testing.T) {
	const findings = 1000
	tx := dbtest.New(t).Unanalyzed(t)
	project, second := dbtest.Reviewed(t, tx, dbtest.Findings{Gone: findings})
	_, err := tx.Exec(context.Background(), `insert into run_files (org_id, run_id, profile, path, status)
		select app_org(), $1, profile, file, 'reviewed' from findings`, second)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(context.Background(), "select id from findings")
	if err != nil {
		t.Fatal(err)
	}
	named, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		t.Fatal(err)
	}

	var coverage []db.RuleCoverageRow
	visited := dbtest.Visited(t, tx, func(q *db.Queries) (err error) {
		coverage, err = q.RuleCoverage(context.Background(), db.RuleCoverageParams{ProjectID: project, Runs: []int32{2}, Findings: named})
		return err
	})

	if len(coverage) != findings {
		t.Errorf("the run reviewed %d of the findings' files, want %d", len(coverage), findings)
	}
	if read := visited["findings"] + visited["run_files"] + visited[dbtest.JoinFilter]; read > 4*findings {
		t.Errorf("the read visited %d rows and pairs for %d files, want at most four each", read, findings)
	}
}
