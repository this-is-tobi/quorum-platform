package exports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/labels"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

type summaryInput struct {
	Project string `path:"project" doc:"The project's slug."`
}

type summaryOutput struct{ Body Exports }

// Exports is what the files of a project would hold, were they made now. It names no finding and nobody.
type Exports struct {
	SARIF       ExportedFindings     `json:"sarif" doc:"The file of SARIF 2.1.0."`
	BenchCases  ExportedCases        `json:"benchCases" doc:"The two files of cases for quorum bench."`
	Agreement   labels.LabelProgress `json:"agreement" doc:"How far the labels the cases are made of are, as get-labels answers it."`
	PublicViews ExportedViews        `json:"publicViews" doc:"How many of the project's runs withhold what their panel discarded."`
}

// ExportedFindings is what the file of SARIF would hold.
type ExportedFindings struct {
	Results   int            `json:"results" doc:"How many findings, with those people set aside left out. A file that would pass GitHub's 10 MB holds fewer, and says how many in its properties."`
	Dismissed int            `json:"dismissed" doc:"How many more it would hold with suppressed=true: those people judged false or not exploitable, or suppressed."`
	LeftOut   map[string]int `json:"leftOut" nullable:"false" doc:"How many are left out either way, by why: no-path, their file is no place in a repository, and over-bounds, past 25,000 results."`
}

// ExportedCases is what the two files of cases would hold.
type ExportedCases struct {
	Tune    ExportedSplit  `json:"tune" doc:"The cases to tune with."`
	HeldOut ExportedSplit  `json:"heldOut" doc:"The held-out cases."`
	LeftOut map[string]int `json:"leftOut" nullable:"false" doc:"How many findings that people spoke of make no case, by why: no-label, nobody said true or false; disagreement, as many said the one as the other; no-commit, no-line, no-path and no-text, what quorum needs to read the claim again; not-blind, held out by its id with a label that is not blind; and over-bounds, past 1,000 cases or 1 MiB."`
}

// ExportedSplit is how many cases a file would hold.
type ExportedSplit struct {
	Cases int `json:"cases" doc:"How many."`
	True  int `json:"true" doc:"How many of them are labelled true."`
	False int `json:"false" doc:"How many are labelled false."`
}

// ExportedViews is how many of a project's runs are public views.
type ExportedViews struct {
	Runs int `json:"runs" doc:"How many are."`
	Of   int `json:"of" doc:"How many runs of the project were read."`
}

// summaryOf counts what the files would hold with what makes them, so that the two say the same.
func summaryOf(ctx context.Context, q *db.Queries, project uuid.UUID, slug string, now time.Time) (Exports, error) {
	var out Exports
	about, err := q.ExportedProject(ctx, project)
	if err != nil {
		return out, err
	}
	out.PublicViews = ExportedViews{Runs: int(about.PublicViews), Of: int(about.Runs)}

	open, err := q.ExportedFindings(ctx, db.ExportedFindingsParams{Project: project, At: now})
	if err != nil {
		return out, err
	}
	all, err := q.ExportedFindings(ctx, db.ExportedFindingsParams{Project: project, Suppressed: true, At: now})
	if err != nil {
		return out, err
	}
	results := min(int(open.InAll), maxResults)
	out.SARIF = ExportedFindings{
		Results: results, Dismissed: min(int(all.InAll), maxResults) - results, LeftOut: map[string]int{},
	}
	count(out.SARIF.LeftOut, leftNoPath, int(open.NoPlace))
	count(out.SARIF.LeftOut, leftBounds, int(open.InAll)-results)

	said, err := labels.SaidIn(ctx, q, project)
	if err != nil {
		return out, err
	}
	out.Agreement = labels.ProgressOf(said)
	// The repository changes no count: the summary says what the labels make, and the file is what asks for the address.
	repository, _ := repositoryOf(about.Repository)
	cases, err := casesOf(ctx, q, project, slug, repository, said)
	if err != nil {
		return out, err
	}
	out.BenchCases.LeftOut = cases.leftOut
	for split, into := range map[string]*ExportedSplit{splitTune: &out.BenchCases.Tune, splitHeldOut: &out.BenchCases.HeldOut} {
		suite, _ := cases.suite(split)
		count(out.BenchCases.LeftOut, leftBounds, len(cases.cases[split])-len(suite.Cases))
		for _, one := range suite.Cases {
			into.Cases++
			if one.Label {
				into.True++
			} else {
				into.False++
			}
		}
	}
	return out, nil
}

// count adds to the count of a reason, which a count of none leaves out.
func count(of map[string]int, why string, n int) {
	if n > 0 {
		of[why] += n
	}
}
