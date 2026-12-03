package ingest_test

import (
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

const handlerFile = "src/handler.ts"

// covering sets what the code-review profile reviewed of the files, and no finding of any.
func covering(entries ...map[string]any) func(d map[string]any) {
	return func(d map[string]any) {
		list := make([]any, len(entries))
		for i, entry := range entries {
			list[i] = entry
		}
		put(d, list, "meta", "profiles", "code-review", "coverage")
	}
}

func coverageOfHandler(status string, more ...func(entry map[string]any)) map[string]any {
	entry := map[string]any{"file": handlerFile, "status": status}
	for _, edit := range more {
		edit(entry)
	}
	return entry
}

// gapOf is a gap of a profile on the handler, in the words quorum writes one.
func gapOf(profile string) func(d map[string]any) {
	return func(d map[string]any) {
		put(d, []any{map[string]any{"profile": profile, "reason": "vote-failed", "file": handlerFile, "detail": "two votes on a finding of the file failed"}}, "meta", "incomplete")
	}
}

// profileGapOf is a gap of the code-review profile that names no file, for the reason given.
func profileGapOf(reason string) func(d map[string]any) {
	return func(d map[string]any) {
		put(d, []any{map[string]any{"profile": "code-review", "reason": reason, "detail": "what is missing, in words"}}, "meta", "incomplete")
	}
}

// laterReason is a reason of a gap that a later release of quorum writes, and 0.18.0 does not know.
const laterReason = "a-later-reason"

// scannerFingerprint is the fingerprint of the finding a scanner's report gave in run 1.
const scannerFingerprint = "5ca1ab1e5ca1ab1e:1"

func TestHistoryCountsNotSeenOnlyWhenTheFileWasReviewedWhole(t *testing.T) {
	// The platform holds 0.18.0 and a later release, 1.0.0, whose gaps may have a reason 0.18.0 does not know.
	later := platformtest.ContractsWithSchema(t, "1.0.0", func(schema map[string]any) {
		reasons := at(schema, "properties", "meta", "properties", "incomplete", "items", "properties", "reason").(map[string]any)
		reasons["enum"] = append(reasons["enum"].([]any), laterReason)
	})
	e := newEnv(t, platformtest.Options{Contracts: later})
	// Run 1 finds the finding, and a finding a scanner's report gave on the same file.
	scanners := keptVerdict(t, scannerFingerprint, func(v map[string]any) { v["foundBy"] = scannerFinding(0) })
	if rec := e.upload("alpha", resultOf(t, 1, []any{keptVerdict(t, fingerprintOfMinimal), scanners}, reportsOf(sarifReport("code-review")))); rec.Code != http.StatusCreated {
		t.Fatalf("run 1 answered %d %q", rec.Code, rec.Body)
	}

	// The run a row uploads is the next one: a run that finds nothing, but for the rows that find the
	// finding again, with the coverage, the gap and the view the row names.
	noFinding := func(edits ...func(d map[string]any)) func(n int) (int, []byte) {
		return func(n int) (int, []byte) {
			return http.StatusCreated, resultOf(t, n, []any{}, edits...)
		}
	}
	securityToo := func(d map[string]any) {
		put(d, clone(t, at(d, "meta", "profiles", "code-review")), "meta", "profiles", "security")
	}
	publicWithDiscarded := func(stated float64) func(n int) (int, []byte) {
		return func(n int) (int, []byte) {
			return http.StatusCreated, variant(t, "public-view.json", func(d map[string]any) {
				put(d, []any{}, "kept")
				put(d, stated, "meta", "profiles", "code-review", "discarded")
				put(d, float64(n), "meta", "durationMs")
			})
		}
	}
	seen := func(verdict func(v map[string]any)) func(n int) (int, []byte) {
		return func(n int) (int, []byte) {
			v := keptVerdict(t, fingerprintOfMinimal, verdict)
			return http.StatusCreated, resultOf(t, n, []any{}, func(d map[string]any) {
				if _, kept := v["confidence"]; !kept {
					put(d, []any{v}, "discarded")
					return
				}
				put(d, []any{v}, "kept")
			})
		}
	}
	unreviewedRun := func(n int) (int, []byte) {
		v := keptVerdict(t, fingerprintOfMinimal, rejected)
		return http.StatusCreated, resultOf(t, n, []any{}, func(d map[string]any) { put(d, []any{v}, "unreviewed") })
	}

	type row struct {
		name string
		make func(n int) (status int, body []byte)
		// want is the item the run has in the history, nil when the run is not listed.
		want *ingest.HistoryItem
	}
	rows := []row{
		{"found again as a kept finding", seen(func(map[string]any) {}), &ingest.HistoryItem{State: "found", List: "kept"}},
		{"found again, discarded", seen(rejected), &ingest.HistoryItem{State: "found", List: "discarded"}},
		{"found again, unreviewed", unreviewedRun, &ingest.HistoryItem{State: "found", List: "unreviewed"}},
		{"the file reviewed whole", noFinding(covering(coverageOfHandler("reviewed"))), &ingest.HistoryItem{State: "not-seen"}},
		{
			"the file excluded",
			noFinding(covering(coverageOfHandler("excluded"))), &ingest.HistoryItem{State: "no-evidence", Why: "excluded"},
		},
		{
			"the file reviewed in part",
			noFinding(covering(coverageOfHandler("partial", func(entry map[string]any) {
				put(entry, []any{map[string]any{"start": 10.0, "end": 20.0, "reason": "token-cap"}}, "left")
			}))), &ingest.HistoryItem{State: "no-evidence", Why: "partial"},
		},
		{
			"the file reviewed, with a range left",
			noFinding(covering(coverageOfHandler("reviewed", func(entry map[string]any) {
				put(entry, []any{map[string]any{"start": 30.0, "end": 31.0, "reason": "review-deadline"}}, "left")
			}))), &ingest.HistoryItem{State: "no-evidence", Why: "partial"},
		},
		{
			"the file left unreviewed, with a reason",
			noFinding(covering(coverageOfHandler("unreviewed", func(entry map[string]any) { put(entry, "token-cap", "reason") }))),
			&ingest.HistoryItem{State: "no-evidence", Why: "unreviewed", Reason: "token-cap"},
		},
		{
			"the file left unreviewed, with none",
			noFinding(covering(coverageOfHandler("unreviewed"))), &ingest.HistoryItem{State: "no-evidence", Why: "unreviewed"},
		},
		{
			"the file absent from the coverage",
			noFinding(covering(map[string]any{"file": "src/other.ts", "status": "reviewed"})), &ingest.HistoryItem{State: "no-evidence", Why: "absent"},
		},
		{
			"the file with no coverage at all",
			noFinding(covering()), &ingest.HistoryItem{State: "no-evidence", Why: "absent"},
		},
		{
			"the file reviewed whole, with a gap of the profile naming it",
			noFinding(covering(coverageOfHandler("reviewed")), gapOf("code-review")),
			&ingest.HistoryItem{State: "no-evidence", Why: "gap", Reason: "vote-failed"},
		},
		{
			"a gap of another profile naming the file: the profile's own coverage holds",
			noFinding(securityToo, covering(coverageOfHandler("reviewed")), gapOf("security")), &ingest.HistoryItem{State: "not-seen"},
		},
		{
			"a public view whose profile withheld discarded findings",
			publicWithDiscarded(4), &ingest.HistoryItem{State: "no-evidence", Why: "withheld"},
		},
		{
			"a public view that withheld none: the 1 discarded finding it states is the 1 it lists",
			publicWithDiscarded(1), &ingest.HistoryItem{State: "not-seen"},
		},
		{
			"a run of another profile",
			func(n int) (int, []byte) {
				return http.StatusCreated, resultOf(t, n, []any{}, func(d map[string]any) {
					put(d, at(d, "meta", "profiles", "code-review"), "meta", "profiles", "security")
					remove(d, "meta", "profiles", "code-review")
				})
			},
			nil,
		},
		{
			"a run stored unread",
			func(n int) (int, []byte) {
				return http.StatusAccepted, variant(t, "newer.json", func(d map[string]any) { put(d, float64(n), "meta", "durationMs") })
			},
			nil,
		},
		{
			"a gap naming the file, which the coverage does not list",
			noFinding(covering(map[string]any{"file": "src/other.ts", "status": "reviewed"}), gapOf("code-review")),
			&ingest.HistoryItem{State: "no-evidence", Why: "absent"},
		},
		{
			"a profile that asked its finder nothing, whose files read reviewed",
			noFinding(covering(coverageOfHandler("reviewed")), func(d map[string]any) { put(d, true, "meta", "profiles", "code-review", "asksNothing") }),
			&ingest.HistoryItem{State: "no-evidence", Why: "unasked"},
		},
		{
			"a gap of the profile of a reason a later release writes",
			noFinding(covering(coverageOfHandler("reviewed")), profileGapOf(laterReason), func(d map[string]any) { put(d, "1.0.0", "meta", "version") }),
			&ingest.HistoryItem{State: "no-evidence", Why: "profile-gap", Reason: laterReason},
		},
	}
	// A gap of the profile that names no file, of a reason that can drop a finding without placing it in a
	// file, which then still reads reviewed: the run's silence is no evidence (PF62, PF66). A reason the
	// platform does not know is one of them, above.
	for _, reason := range []string{
		"findings-capped", "finding-unreadable", "research-unusable", "research-failed", "provider-down", "request-too-large",
		"token-cap", "review-deadline", "interrupted",
	} {
		rows = append(rows, row{
			"a gap of the profile that names no file, " + reason, noFinding(covering(coverageOfHandler("reviewed")), profileGapOf(reason)),
			&ingest.HistoryItem{State: "no-evidence", Why: "profile-gap", Reason: reason},
		})
	}
	// A gap whose files the coverage lists, each unreviewed with its reason, says nothing of another file: the
	// file's own coverage answers (PF66).
	for _, left := range [][2]string{{"assets/logo.png", "binary"}, {".env", "secret"}} {
		file, reason := left[0], left[1]
		rows = append(rows, row{
			"a " + reason + " gap, which leaves the file reviewed whole not seen",
			noFinding(covering(coverageOfHandler("reviewed"), map[string]any{"file": file, "status": "unreviewed", "reason": reason}), profileGapOf(reason)),
			&ingest.HistoryItem{State: "not-seen"},
		})
	}
	rows = append(rows, row{
		"a gap of a scanner report, which says nothing of a finder's finding",
		noFinding(covering(coverageOfHandler("reviewed")), profileGapOf("report-partial")),
		&ingest.HistoryItem{State: "not-seen"},
	})
	// The rows of the scanner's finding: a run reads its candidates only from a report of its scanner.
	forScanners := []row{
		{
			"a scanner's finding in a run that read no report of its scanner",
			noFinding(covering(coverageOfHandler("reviewed"))),
			&ingest.HistoryItem{State: "no-evidence", Why: "no-report", Reason: "example-scanner"},
		},
		{
			"a scanner's finding in a run that read its scanner's report for another profile alone",
			noFinding(securityToo, covering(coverageOfHandler("reviewed")), reportsOf(sarifReport("security"))),
			&ingest.HistoryItem{State: "no-evidence", Why: "no-report", Reason: "example-scanner"},
		},
		{
			"a scanner's finding in a run that read its scanner's report",
			noFinding(covering(coverageOfHandler("reviewed")), reportsOf(sarifReport("code-review"))),
			&ingest.HistoryItem{State: "not-seen"},
		},
	}
	// A gap of a scanner report can leave a scanner's candidates unread, so it is no evidence of a scanner's
	// finding, though the run read a report of its scanner (PF66).
	for _, reason := range []string{"report-unreadable", "report-partial", "issues-capped"} {
		forScanners = append(forScanners, row{
			"a scanner's finding in a run with a gap of its reports, " + reason,
			noFinding(covering(coverageOfHandler("reviewed")), reportsOf(sarifReport("code-review")), profileGapOf(reason)),
			&ingest.HistoryItem{State: "no-evidence", Why: "profile-gap", Reason: reason},
		})
	}
	runOf := map[string]int{}
	for i, row := range append(slices.Clone(rows), forScanners...) {
		n := i + 2
		runOf[row.name] = n
		status, body := row.make(n)
		if rec := e.upload("alpha", body); rec.Code != status {
			t.Fatalf("%s: run %d answered %d %q, want %d", row.name, n, rec.Code, rec.Body, status)
		}
	}

	items := e.history(t, e.finding("alpha", fingerprintOfMinimal).ID)

	// byRun is a history's items by their run's number, which it lists in order.
	byRun := func(items []ingest.HistoryItem) map[int]ingest.HistoryItem {
		out := map[int]ingest.HistoryItem{}
		previous := 0
		for _, item := range items {
			if item.Run <= previous {
				t.Errorf("the history lists run %d after run %d: it runs in the order of the numbers", item.Run, previous)
			}
			previous = item.Run
			out[item.Run] = item
		}
		return out
	}
	finders, scanned := byRun(items), byRun(e.history(t, e.finding("alpha", scannerFingerprint).ID))
	for name, history := range map[string]map[int]ingest.HistoryItem{"the finding": finders, "the scanner's finding": scanned} {
		if first := history[1]; first != (ingest.HistoryItem{Run: 1, State: "found", List: "kept", File: handlerFile}) {
			t.Errorf("run 1 is %+v in the history of %s, want it found as a kept finding", first, name)
		}
	}
	check := func(history map[int]ingest.HistoryItem, rows []row) {
		for _, row := range rows {
			t.Run(row.name, func(t *testing.T) {
				got, listed := history[runOf[row.name]]
				switch {
				case row.want == nil && listed:
					t.Errorf("run %d is listed as %+v, want it left out of the history", runOf[row.name], got)
				case row.want != nil && !listed:
					t.Errorf("run %d is not listed, want %+v", runOf[row.name], *row.want)
				case row.want != nil:
					want := *row.want
					want.Run, want.File = runOf[row.name], handlerFile
					if got != want {
						t.Errorf("run %d is %+v in the history, want %+v", runOf[row.name], got, want)
					}
				}
			})
		}
	}
	check(finders, rows)
	check(scanned, forScanners)
	// The scanner's rows are runs of the profile too, which the finding's history lists.
	listed := 1 + len(forScanners)
	for _, row := range rows {
		if row.want != nil {
			listed++
		}
	}
	if len(items) != listed {
		t.Errorf("the history holds %d items, want %d: run 1 and the runs of the profile that were read", len(items), listed)
	}
}

func TestARunThatDoesNotSeeAFindingNeverResolvesIt(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	if rec := e.upload("alpha", resultOf(t, 1, []any{keptVerdict(t, fingerprintOfMinimal)})); rec.Code != http.StatusCreated {
		t.Fatalf("run 1 answered %d %q", rec.Code, rec.Body)
	}
	before := e.finding("alpha", fingerprintOfMinimal)
	// A person judged it.
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id) values (app_org(), $1, 'judgement', 'true', 'person', $2)",
			before.ID, e.person.ID)
	})

	// Four runs follow that review the file whole and find nothing there.
	for n := 2; n <= 5; n++ {
		if rec := e.upload("alpha", resultOf(t, n, []any{}, covering(coverageOfHandler("reviewed")))); rec.Code != http.StatusCreated {
			t.Fatalf("run %d answered %d %q", n, rec.Code, rec.Body)
		}
	}

	items := e.history(t, before.ID)

	if len(items) != 5 {
		t.Fatalf("the history holds %d items, want 5", len(items))
	}
	for _, item := range items[1:] {
		if item.State != "not-seen" {
			t.Errorf("run %d is %+v, want not seen: the file was reviewed whole", item.Run, item)
		}
	}
	if after := e.finding("alpha", fingerprintOfMinimal); !reflect.DeepEqual(after, before) {
		t.Errorf("the finding was %+v and is %+v: a run that does not see it changes nothing of it", before, after)
	}
	var decisions, lifecycle int
	var value string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&decisions}, "select count(*) from decisions")
		o.Scan([]any{&lifecycle}, "select count(*) from decisions where axis = 'lifecycle'")
		o.Scan([]any{&value}, "select value from decisions where axis = 'judgement'")
	})
	if decisions != 1 || lifecycle != 0 || value != "true" {
		t.Errorf("the finding holds %d decisions, %d of its lifecycle, and the judgement %q, want the person's alone: nothing resolved it", decisions, lifecycle, value)
	}
}
