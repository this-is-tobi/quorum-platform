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
