package stats

import (
	"context"
	"encoding/json"
	"math"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	defaultRuns = 20
	mostRuns    = 100
	viewPublic  = "public"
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

// RunFiles is a run's coverage, each file of each profile in one of five places.
type RunFiles struct {
	Whole      int `json:"whole" doc:"Reviewed, nothing left and no gap."`
	Part       int `json:"part" doc:"Partial, or reviewed with a range left."`
	Excluded   int `json:"excluded" doc:"Left out of the review."`
	Unreviewed int `json:"unreviewed" doc:"Any other status."`
	Gap        int `json:"gap" doc:"Reviewed, no range left, and a gap of the profile names the file."`
}

type runsInput struct {
	Project string `query:"project" required:"true" maxLength:"64" doc:"The project's slug."`
	Last    int32  `query:"last" default:"20" minimum:"1" maximum:"100" doc:"How many runs, the newest that were read."`
}

type runsOutput struct{ Body RunStats }

// usageOf reads a run's usage as its result states it: tokens as whole numbers, the cost when it is stated.
// A usage that is no object, or a number that is no number, is none.
func usageOf(raw []byte) (in, out *int64, cost *float64) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	var usage struct {
		InputTokens  *float64 `json:"inputTokens"`
		OutputTokens *float64 `json:"outputTokens"`
		CostUsd      *float64 `json:"costUsd"`
	}
	if json.Unmarshal(raw, &usage) != nil {
		return nil, nil, nil
	}
	whole := func(n *float64) *int64 {
		if n == nil || math.IsNaN(*n) || math.IsInf(*n, 0) || *n < 0 || *n > math.MaxInt64/2 {
			return nil
		}
		v := int64(math.Round(*n))
		return &v
	}
	return whole(usage.InputTokens), whole(usage.OutputTokens), usage.CostUsd
}

// coverageKey is a run's coverage of one file of one profile.
type coverageKey struct {
	run           int32
	profile, path string
}

// absences counts, for each run, the findings found before it of a profile it ran that it holds no verdict of,
// by what the history says of its silence: the same rule as each finding's history reads, in one place.
func absences(rows []db.RunAbsencesRow, coverage []db.RunCoverageRow) (reviewedWhole, noEvidence map[int32]int) {
	reviewedWhole, noEvidence = map[int32]int{}, map[int32]int{}
	byFile := make(map[coverageKey]db.RunCoverageRow, len(coverage))
	for _, c := range coverage {
		byFile[coverageKey{c.Run, c.Profile, c.Path}] = c
	}
	for _, row := range rows {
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
				covered, err := q.RunFileCounts(ctx, db.RunFileCountsParams{ProjectID: id, Runs: numbers})
				if err != nil {
					return err
				}
				silent, err := q.RunAbsences(ctx, db.RunAbsencesParams{ProjectID: id, Runs: numbers})
				if err != nil {
					return err
				}
				coverage, err := q.RunCoverage(ctx, db.RunCoverageParams{ProjectID: id, Runs: numbers})
				if err != nil {
					return err
				}
				files := make(map[int32]RunFiles, len(covered))
				for _, c := range covered {
					files[c.Run] = RunFiles{Whole: int(c.Whole), Part: int(c.Part), Excluded: int(c.Excluded), Unreviewed: int(c.Unreviewed), Gap: int(c.Gap)}
				}
				whole, noEvidence := absences(silent, coverage)
				for _, r := range rows {
					run := RunStat{
						Number: int(r.Number), ReceivedAt: r.ReceivedAt, View: r.View, Kept: int(r.Kept), New: int(r.FoundFirst),
						SeenBefore:           int(r.Kept - r.FoundFirst),
						NotSeenReviewedWhole: whole[r.Number], NotSeenNoEvidence: noEvidence[r.Number],
						Gaps: int(r.Gaps), FirstGap: r.FirstGap, Files: files[r.Number], DurationMs: r.DurationMs,
					}
					if r.View != viewPublic {
						run.TokensIn, run.TokensOut, run.CostUsd = usageOf(r.Usage)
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
