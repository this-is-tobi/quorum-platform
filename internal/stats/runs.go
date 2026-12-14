package stats

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// RunStats is what the last runs that were read say, for the graphs of kept findings, coverage, time and tokens.
type RunStats struct {
	AsOf time.Time `json:"asOf" doc:"The time every number of the answer is of."`
	Runs []RunStat `json:"runs" nullable:"false" doc:"The last runs that were read, the oldest first."`
}

// RunStat is one run.
type RunStat struct {
	Number               int       `json:"number" doc:"The run's number in its project."`
	ReceivedAt           time.Time `json:"receivedAt" doc:"When the platform received the result."`
	View                 string    `json:"view" enum:"full,public" doc:"A full result or a public view."`
	Kept                 int       `json:"kept" doc:"The run's kept occurrences."`
	New                  int       `json:"new" doc:"Of those, the findings this run found first."`
	SeenBefore           int       `json:"seenBefore" doc:"Of those, the findings an earlier run found."`
	NotSeenReviewedWhole int       `json:"notSeenReviewedWhole" doc:"Findings found before, of a profile the run ran, that it holds no verdict of while it reviewed their file whole."`
	NotSeenNoEvidence    int       `json:"notSeenNoEvidence" doc:"The same findings where its silence is no evidence."`
	Gaps                 int       `json:"gaps" doc:"The gaps its result lists (meta.incomplete)."`
	FirstGap             string    `json:"firstGap,omitempty" doc:"quorum's reason code of the first gap."`
	Files                RunFiles  `json:"files" doc:"What the run reviewed of its files, one for each profile's coverage of a path."`
	DurationMs           *int64    `json:"durationMs,omitempty" doc:"How long the review took, as the result states it."`
	TokensIn             *int64    `json:"tokensIn,omitempty" doc:"meta.usage.inputTokens; absent in a public view and when the result holds none."`
	TokensOut            *int64    `json:"tokensOut,omitempty" doc:"meta.usage.outputTokens; absent in a public view and when the result holds none."`
	CostUsd              *float64  `json:"costUsd,omitempty" doc:"meta.usage.costUsd, only when the result states one."`
}

// RunFiles is a run's coverage, the one a run's own page gives.
type RunFiles = ingest.RunFiles

type runsInput struct {
	Project string `query:"project" required:"true" maxLength:"64" doc:"The project's slug."`
	Last    int32  `query:"last" default:"20" minimum:"1" maximum:"100" doc:"How many runs, the newest that were read."`
}

type runsOutput struct{ Body RunStats }

// coverageKey is a run's coverage of one file of one profile.
type coverageKey struct {
	run           int32
	profile, path string
}

// absences counts, for each run, the findings found before it of a profile it ran that it holds no verdict of, by what
// the history says of its silence: the same rule as each finding's history reads, in one place. When keep is given, only
// the findings it says yes to are counted.
func absences(rows []db.RunAbsencesRow, coverage []db.RunCoverageRow, keep func(finding uuid.UUID) bool) (reviewedWhole, noEvidence map[int32]int) {
	reviewedWhole, noEvidence = map[int32]int{}, map[int32]int{}
	byFile := make(map[coverageKey]db.RunCoverageRow, len(coverage))
	for _, c := range coverage {
		byFile[coverageKey{c.Run, c.Profile, c.Path}] = c
	}
	for _, row := range rows {
		if keep != nil && !keep(row.Finding) {
			continue
		}
		history := db.FindingHistoryRow{
			Run: row.Run, File: row.File, Withheld: row.Withheld, AsksNothing: row.AsksNothing,
			ProfileGap: row.ProfileGap, NoReport: row.NoReport, Scanner: row.Scanner,
		}
		if c, ok := byFile[coverageKey{row.Run, row.Profile, row.File}]; ok {
			history.FileStatus, history.FileReason, history.HasLeft, history.HasGap, history.GapReason = &c.Status, c.Reason, c.HasLeft, c.HasGap, c.GapReason
		}
		switch ingest.HistoryItemOf(history).State {
		case ingest.StateNotSeen:
			reviewedWhole[row.Run]++
		case ingest.StateNoEvidence:
			noEvidence[row.Run]++
		}
	}
	return reviewedWhole, noEvidence
}

// silences reads what each of the runs named says of the findings it holds no verdict of: those it reviewed whole, and
// those where its silence is no evidence. Every reader of a run's silence reads it here.
func silences(ctx context.Context, q *db.Queries, project uuid.UUID, runs []int32, keep func(finding uuid.UUID) bool) (reviewedWhole, noEvidence map[int32]int, err error) {
	rows, err := q.RunAbsences(ctx, db.RunAbsencesParams{ProjectID: project, Runs: runs})
	if err != nil {
		return nil, nil, err
	}
	coverage, err := q.RunCoverage(ctx, db.RunCoverageParams{ProjectID: project, Runs: runs})
	if err != nil {
		return nil, nil, err
	}
	reviewedWhole, noEvidence = absences(rows, coverage, keep)
	return reviewedWhole, noEvidence, nil
}

// OpenNotSeen counts the open findings of a project that a run, which was read, did not see: of a profile it ran, found
// before it, with no verdict of it in the run, whose file it reviewed whole. It is what the graphs of the runs count
// of every finding, read as they read it.
func OpenNotSeen(ctx context.Context, q *db.Queries, project uuid.UUID, run int32) (int, error) {
	ids, err := q.OpenFindings(ctx, project)
	if err != nil {
		return 0, err
	}
	open := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		open[id] = struct{}{}
	}
	notSeen, _, err := silences(ctx, q, project, []int32{run}, func(finding uuid.UUID) bool {
		_, isOpen := open[finding]
		return isOpen
	})
	return notSeen[run], err
}

func registerRuns(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	register(a, reg, "get-stats-runs", "/v1/stats/runs", "The last runs of a project that were read: what they kept, covered, took and cost", authz.RunsRead,
		func(ctx context.Context, in *runsInput) (*runsOutput, error) {
			out := RunStats{Runs: []RunStat{}}
			asOf, err := snapshot(ctx, s, clock, func(q *db.Queries, _ time.Time) error {
				id, err := requiredProjectOf(ctx, q, in.Project)
				if err != nil {
					return err
				}
				rows, err := q.RunStatsRows(ctx, db.RunStatsRowsParams{ProjectID: id, Last: in.Last})
				if err != nil {
					return err
				}
				numbers := make([]int32, len(rows))
				for i, r := range rows {
					numbers[i] = r.Number
				}
				found, err := q.RunFoundFirst(ctx, db.RunFoundFirstParams{ProjectID: id, Runs: numbers})
				if err != nil {
					return err
				}
				foundFirst := make(map[int32]int32, len(found))
				for _, f := range found {
					foundFirst[f.Number] = f.FoundFirst
				}
				covered, err := q.RunFileCounts(ctx, db.RunFileCountsParams{ProjectID: id, Runs: numbers})
				if err != nil {
					return err
				}
				files := make(map[int32]RunFiles, len(covered))
				for _, c := range covered {
					files[c.Run] = ingest.RunFilesOf(c)
				}
				whole, noEvidence, err := silences(ctx, q, id, numbers, nil)
				if err != nil {
					return err
				}
				for _, r := range rows {
					run := RunStat{
						Number: int(r.Number), ReceivedAt: r.ReceivedAt, View: r.View, Kept: int(r.Kept), New: int(foundFirst[r.Number]),
						SeenBefore:           int(r.Kept - foundFirst[r.Number]),
						NotSeenReviewedWhole: whole[r.Number], NotSeenNoEvidence: noEvidence[r.Number],
						Gaps: int(r.Gaps), FirstGap: r.FirstGap, Files: files[r.Number], DurationMs: r.DurationMs,
					}
					if r.View != ingest.ViewPublic {
						run.TokensIn, run.TokensOut, run.CostUsd = ingest.UsageOf(r.Usage)
					}
					out.Runs = append(out.Runs, run)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			out.AsOf = asOf
			return &runsOutput{Body: out}, nil
		})
}
