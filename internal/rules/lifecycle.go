package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// provenanceCI is how a result that a CI job submitted reached the platform: the only one a rule counts.
const provenanceCI = "ci"

// countingEvents are the events of a workflow whose run on the default branch counts for a rule: a push, a schedule and a run a
// person started by hand reviewed the branch as it stands. A run of a pull request reviews changes that are not in the branch.
var countingEvents = []string{"push", "schedule", "workflow_dispatch"}

// branchRef is the ref a job on a branch runs on, as the claims of its token name it.
func branchRef(branch string) string { return "refs/heads/" + branch }

// Counts says whether a run counts for the rule of its project: a result that a CI job submitted, on the project's default branch,
// by a push, a schedule or a manual start. An upload never counts, whatever its result says of its branch, and no run counts
// for a project that has no default branch.
func Counts(run ingest.ReadRun, defaultBranch string) bool {
	return defaultBranch != "" && run.Provenance == provenanceCI && run.Claims != nil &&
		run.Claims.Ref == branchRef(defaultBranch) && slices.Contains(countingEvents, run.Claims.Event)
}

// LastCounting is the last run of a project that Counts on its default branch, which says what the branch holds, or nil when there is
// none.
func LastCounting(ctx context.Context, q *db.Queries, project uuid.UUID, defaultBranch string) (*db.LastCountingRunRow, error) {
	if defaultBranch == "" {
		return nil, nil
	}
	run, err := q.LastCountingRun(ctx, db.LastCountingRunParams{ProjectID: project, Ref: branchRef(defaultBranch), Events: countingEvents})
	if errors.Is(err, store.ErrNoRows) {
		return nil, nil
	}
	return &run, err
}

// ruleDecision is one lifecycle decision of a rule, as InsertRuleLifecycleDecisions reads it: the finding, the decision of its
// lifecycle the rule read and follows, which is none for a finding no one decided, the rule that decides and what it keeps.
type ruleDecision struct {
	Finding  uuid.UUID           `json:"finding"`
	Head     *uuid.UUID          `json:"head"`
	Decider  uuid.UUID           `json:"decider"`
	Value    string              `json:"value"`
	Evidence triage.RuleEvidence `json:"evidence"`
}

// Resolve is an ingest.AfterRead that makes the decisions of a project's rule about its findings' lifecycle, after Recheck. It
// reopens the finding a rule resolved that the run found again, and resolves the open findings that the rule's count of complete
// runs no longer see.
//
// A finding the rule resolved is open again when any run that was read finds it, of any provenance, or one of its aliases: a pull
// request's, an upload's. The reopening does not wait for the rule, which a person may have removed since, and a person's
// resolving is never reopened, since only the rule's is read. A run older than the runs the resolving counted, read late, is the
// history of the finding and does not contradict it.
//
// The rule resolves an open finding once N complete runs have not seen it since a run last found it, where a complete run is one
// that Counts and that reviewed the finding's file whole, as the finding's history says of it (ingest.HistoryItemOf): a run that
// is no evidence neither counts nor resets the count, and a run that found the finding ends the runs the count is of, as does the
// newest run a resolution of the rule's in the finding's lifecycle counted, which a person reopened: the rule never resolves a finding
// again with an absence it used. A finding is the canonical one, an alias being none, and a finding that a person decides the
// lifecycle of at the same time is left as the person decided it.
func Resolve(ctx context.Context, q *db.Queries, run ingest.ReadRun) (ingest.Decided, error) {
	var decided ingest.Decided
	var err error
	if decided.Reopened, err = reopen(ctx, q, run); err != nil {
		return decided, err
	}
	rule, err := q.ProjectRule(ctx, run.ProjectID)
	if err != nil {
		return decided, fmt.Errorf("reading the rule of the project, for run #%d: %w", run.Number, err)
	}
	if rule.RuleID == nil || rule.ResolveAfterRuns == nil || !Counts(run, rule.DefaultBranch) {
		return decided, nil
	}
	decided.Resolved, err = resolve(ctx, q, run, *rule.RuleID, *rule.ResolveAfterRuns, rule.DefaultBranch)
	return decided, err
}

// reopen opens again the findings a rule resolved that a run holds an occurrence of, and returns how many.
func reopen(ctx context.Context, q *db.Queries, run ingest.ReadRun) (int, error) {
	found, err := q.RuleResolvedFound(ctx, db.RuleResolvedFoundParams{RunID: run.ID, Number: run.Number})
	if err != nil {
		return 0, fmt.Errorf("reading the findings a rule resolved that run #%d found: %w", run.Number, err)
	}
	decisions := make([]ruleDecision, 0, len(found))
	for _, f := range found {
		if f.Rule == nil {
			continue
		}
		head := f.Head
		decisions = append(decisions, ruleDecision{
			Finding: f.FindingID, Head: &head, Decider: *f.Rule, Value: triage.Open, Evidence: triage.RuleEvidence{FoundIn: int(run.Number)},
		})
	}
	return write(ctx, q, decisions)
}

// walkChunk is how many counting runs the walk back reads at once, whatever the rule's count: a finding whose file most pushes do not
// review whole has few absences to find, and reads back through many runs for them, so that a chunk of the rule's count would take
// two queries for each few runs.
const walkChunk = 100

// pending is an open finding the rule has not decided yet, with the runs found so far that did not see it, the newest first.
type pending struct {
	finding  db.RuleOpenFindingsRow
	absences []triage.RuleAbsence
}

// since is the number of the newest run that counts for nothing of the finding: the last run that found it, or the newest run that a
// resolution of the rule's, which a person reopened, counted as not seeing it. The rule counts the runs after it alone, so that
// it never resolves a finding again with an absence it used, which a person's reopening would otherwise make the next run repeat.
func since(f db.RuleOpenFindingsRow) int32 {
	return max(f.LastRun, f.RuleFloor)
}

// resolve resolves the open findings of the project that the run did not see, and that the n counting runs before it, not counting
// those that said nothing of the finding, did not see either. Each chunk of the walk reads what its runs say of the findings that
// still wait alone, which are fewer with each chunk, and never of every finding of the project. It returns how many it resolved.
func resolve(ctx context.Context, q *db.Queries, run ingest.ReadRun, rule uuid.UUID, after int32, branch string) (int, error) {
	n := int(after)
	open, err := q.RuleOpenFindings(ctx, run.ProjectID)
	if err != nil {
		return 0, fmt.Errorf("reading the open findings of the project, for run #%d: %w", run.Number, err)
	}
	byID := make(map[uuid.UUID]db.RuleOpenFindingsRow, len(open))
	for _, f := range open {
		if since(f) < run.Number {
			byID[f.ID] = f
		}
	}
	if len(byID) == 0 {
		return 0, nil
	}

	candidates, err := notSeen(ctx, q, run.ProjectID, []int32{run.Number}, slices.Collect(maps.Keys(byID)))
	if err != nil {
		return 0, err
	}
	waiting := make(map[uuid.UUID]*pending, len(candidates[run.Number]))
	for id, file := range candidates[run.Number] {
		waiting[id] = &pending{finding: byID[id], absences: []triage.RuleAbsence{{Run: int(run.Number), File: file}}}
	}

	var done []*pending
	below := run.Number
	for len(waiting) > 0 {
		counting, err := q.CountingRuns(ctx, db.CountingRunsParams{
			ProjectID: run.ProjectID, Ref: branchRef(branch), Events: countingEvents,
			Above: oldestSince(waiting), Below: below, RowLimit: walkChunk,
		})
		if err != nil {
			return 0, fmt.Errorf("reading the runs that count before run #%d: %w", below, err)
		}
		if len(counting) == 0 {
			break
		}
		below = counting[len(counting)-1]
		seen, err := notSeen(ctx, q, run.ProjectID, counting, slices.Collect(maps.Keys(waiting)))
		if err != nil {
			return 0, err
		}
		for _, number := range counting {
			for id, p := range waiting {
				switch file, absent := seen[number][id]; {
				case number <= since(p.finding):
					delete(waiting, id)
				case absent:
					p.absences = append(p.absences, triage.RuleAbsence{Run: int(number), File: file})
					if len(p.absences) == n {
						done = append(done, p)
						delete(waiting, id)
					}
				}
			}
		}
		// A chunk that comes back short is the last: no run is left to ask for beyond it.
		if len(counting) < walkChunk {
			break
		}
	}

	sort.Slice(done, func(i, j int) bool { return done[i].finding.Number < done[j].finding.Number })
	decisions := make([]ruleDecision, len(done))
	for i, p := range done {
		var head *uuid.UUID
		if p.finding.LifecycleHead != uuid.Nil {
			head = &p.finding.LifecycleHead
		}
		slices.Reverse(p.absences)
		decisions[i] = ruleDecision{
			Finding: p.finding.ID, Head: head, Decider: rule, Value: triage.Resolved,
			Evidence: triage.RuleEvidence{After: n, Branch: branch, Absences: p.absences},
		}
	}
	return write(ctx, q, decisions)
}

// oldestSince is the lowest of the runs that the findings that wait count after: the runs up to it say nothing that counts for any of them.
func oldestSince(waiting map[uuid.UUID]*pending) int32 {
	oldest := int32(-1)
	for _, p := range waiting {
		if oldest < 0 || since(p.finding) < oldest {
			oldest = since(p.finding)
		}
	}
	return oldest
}

// notSeen reads what the runs named say of the findings named, which they hold no verdict of: for each run, and each finding whose
// file the run reviewed whole in the finding's profile, the file. A run that is no evidence of a finding, and a run that did not run
// its profile, are left out, since neither counts nor resets the count of the finding. It reads those findings alone, and the
// coverage of their files alone, so that a walk's cost is of the findings that still wait and not of every finding of the project.
func notSeen(ctx context.Context, q *db.Queries, project uuid.UUID, runs []int32, findings []uuid.UUID) (map[int32]map[uuid.UUID]string, error) {
	rows, err := q.RuleAbsences(ctx, db.RuleAbsencesParams{ProjectID: project, Runs: runs, Findings: findings})
	if err != nil {
		return nil, fmt.Errorf("reading what runs %v did not see: %w", runs, err)
	}
	coverage, err := q.RuleCoverage(ctx, db.RuleCoverageParams{ProjectID: project, Runs: runs, Findings: findings})
	if err != nil {
		return nil, fmt.Errorf("reading what runs %v reviewed: %w", runs, err)
	}
	type key struct {
		run           int32
		profile, path string
	}
	byFile := make(map[key]*db.RunCoverageRow, len(coverage))
	for _, c := range coverage {
		row := db.RunCoverageRow(c)
		byFile[key{c.Run, c.Profile, c.Path}] = &row
	}
	seen := make(map[int32]map[uuid.UUID]string, len(runs))
	for _, row := range rows {
		if item := ingest.AbsenceOf(db.RunAbsencesRow(row), byFile[key{row.Run, row.Profile, row.File}]); item.State == ingest.StateNotSeen {
			if seen[row.Run] == nil {
				seen[row.Run] = map[uuid.UUID]string{}
			}
			seen[row.Run][row.Finding] = item.File
		}
	}
	return seen, nil
}

// write records the decisions of a rule in one statement. A finding whose lifecycle a person decided at the same time, whose
// decision the write meets, is left out of what it writes, and the rule skips it. It returns how many it wrote.
func write(ctx context.Context, q *db.Queries, decisions []ruleDecision) (int, error) {
	if len(decisions) == 0 {
		return 0, nil
	}
	raw, err := json.Marshal(decisions)
	if err != nil {
		return 0, err
	}
	written, err := q.InsertRuleLifecycleDecisions(ctx, raw)
	if err != nil {
		return 0, fmt.Errorf("recording the decisions of the rule on %d findings: %w", len(decisions), err)
	}
	return len(written), nil
}
