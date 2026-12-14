package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// familyV1 is the family of releases whose results this file reads, as the manifest names it.
const familyV1 = "v1"

// resultV1 is what the platform keeps of the verdicts of a result of the family v1, quorum 0.18.0 and the
// releases that write the same shape: three lists, each verdict an occurrence of the finding its fingerprint
// names (Decision 17). It is decoded from a document the schema and the cross-checks have passed. What it
// does not name, the meta, is read where the run is: see summarize.
type resultV1 struct {
	Kept       []verdictV1 `json:"kept"`
	Discarded  []verdictV1 `json:"discarded"`
	Unreviewed []verdictV1 `json:"unreviewed"`
}

// verdictV1 is a verdict, in the words of the schema. The three lists hold the same shape, a public view's
// holding fewer votes' fields.
type verdictV1 struct {
	ID           string          `json:"id"`
	Fingerprint  string          `json:"fingerprint"`
	Profile      string          `json:"profile"`
	File         string          `json:"file"`
	Line         int64           `json:"line"`
	CitedLine    *int64          `json:"citedLine"`
	Category     string          `json:"category"`
	Rule         *string         `json:"rule"`
	Summary      string          `json:"summary"`
	Evidence     string          `json:"evidence"`
	EvidenceRow  *int64          `json:"evidenceRow"`
	QuoteMatched bool            `json:"quoteMatched"`
	FoundBy      json.RawMessage `json:"foundBy"`
	TestCoverage *string         `json:"testCoverage"`
	Function     *string         `json:"function"`
	KeptVotes    int64           `json:"keptVotes"`
	TotalVotes   int64           `json:"totalVotes"`
	Confidence   *string         `json:"confidence"`
	Votes        []voteV1        `json:"votes"`
	RelatedCode  json.RawMessage `json:"relatedCode"`
}

// voteV1 is a vote. A full result holds the voter's answer in vote, or null when none came, and the error
// or the failure that says why; a public view holds keep alone, null when none came, and no reasoning.
type voteV1 struct {
	Angle             string          `json:"angle"`
	Vote              *answerV1       `json:"vote"`
	Keep              *bool           `json:"keep"`
	Error             *string         `json:"error"`
	Failure           json.RawMessage `json:"failure"`
	RelatedCode       *int64          `json:"relatedCode"`
	QuotesRelatedCode *bool           `json:"quotesRelatedCode"`
}

type answerV1 struct {
	Keep      bool   `json:"keep"`
	Reasoning string `json:"reasoning"`
}

// voteRow is a vote as the table of votes takes it, in the order the result gives them: a vote that
// gave no answer rejects, and its failure says why. The list is handed to the database as one JSON
// value, so that a field a vote lacks is none, which a list of columns cannot say.
type voteRow struct {
	Position          int             `json:"position"`
	Lens              string          `json:"lens"`
	Keep              bool            `json:"keep"`
	Reasoning         *string         `json:"reasoning,omitempty"`
	Error             *string         `json:"error,omitempty"`
	Failure           json.RawMessage `json:"failure,omitempty"`
	RelatedCode       *int32          `json:"related_code,omitempty"`
	QuotesRelatedCode *bool           `json:"quotes_related_code,omitempty"`
}

// decodeV1 reads the verdicts of a document that has passed the schema and the cross-checks. Its
// text already holds U+0000 as its label, so that every value kept is one a column holds.
func decodeV1(doc map[string]any) (resultV1, error) {
	var result resultV1
	raw, err := marshal(map[string]any{"kept": doc["kept"], "discarded": doc["discarded"], "unreviewed": doc["unreviewed"]})
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(raw, &result)
	return result, err
}

// column is a number as a column of four bytes keeps it: a result may hold a line, a count or an index
// of up to 2^53-1, and the platform keeps what the column holds, its largest for a number past it. The
// exact bytes of the run keep the number as it was written.
func column(n int64) int32 {
	return int32(min(max(n, 0), math.MaxInt32))
}

func columnOf(n *int64) *int32 {
	if n == nil {
		return nil
	}
	c := column(*n)
	return &c
}

// rawOrNil is a JSON value as a column of jsonb takes it, none for a value the result left out or wrote
// as null.
func rawOrNil(raw json.RawMessage) []byte {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return raw
}

// sighting is what a verdict's fingerprint meets in the project when a run reads it first: the finding it
// names, and whether this run made it.
type sighting struct {
	finding uuid.UUID
	created bool
}

// readV1 writes the verdicts of a run of the family v1, in the transaction q belongs to, which holds the
// project's row so that two runs of a project are read one after the other (Decision 17). Each verdict is an
// occurrence of the finding its fingerprint names in the project, found whatever list it sits in: that
// finding, or a new one numbered by the project's next. The finding's first and last run are the least and
// the greatest of the runs that found it, so a run read later never moves them wrongly.
//
// A fingerprint the run holds twice is one occurrence, the first verdict's in the order kept, discarded,
// unreviewed, since an occurrence is a finding's in a run once. quorum does not write two, and a result that
// does is no reason for a failure. And for each profile, the kept verdicts are counted as new when their
// finding was made by this run and as seen before when it was the project's already (Decision 34's upload
// line), in the counts of the run's summary.
func readV1(ctx context.Context, q *db.Queries, run Run, doc resultV1) error {
	found := map[string]sighting{}
	for _, list := range []struct {
		name     string
		verdicts []verdictV1
	}{{"kept", doc.Kept}, {"discarded", doc.Discarded}, {"unreviewed", doc.Unreviewed}} {
		for position, verdict := range list.verdicts {
			seen, again := found[verdict.Fingerprint]
			if !again {
				finding, created, err := findFinding(ctx, q, run, verdict)
				if err != nil {
					return err
				}
				seen = sighting{finding: finding, created: created}
				found[verdict.Fingerprint] = seen
				if err := writeOccurrence(ctx, q, run, seen.finding, list.name, position, verdict); err != nil {
					return err
				}
			}
			if list.name == "kept" {
				run.summary.count(verdict.Profile, seen.created)
			}
		}
	}
	return nil
}

// findFinding is the finding of the verdict's fingerprint in the run's project, which the run now counts
// among the runs that found it, and whether the run made it. A fingerprint of a finding that was merged into
// another is still that finding's, and its occurrence is written as its own, since no occurrence moves: the
// finding it was merged into counts the run for it too, as the one that was found.
func findFinding(ctx context.Context, q *db.Queries, run Run, verdict verdictV1) (finding uuid.UUID, created bool, err error) {
	touched, err := q.TouchFinding(ctx, db.TouchFindingParams{RunID: run.ID, Fingerprint: verdict.Fingerprint, Function: verdict.Function})
	if err == nil {
		if touched.MergedInto != nil {
			err = q.TouchCanonical(ctx, db.TouchCanonicalParams{RunID: run.ID, Canonical: *touched.MergedInto})
		}
		return touched.ID, false, err
	}
	if !errors.Is(err, store.ErrNoRows) {
		return uuid.Nil, false, err
	}
	number, err := q.TakeFindingNumber(ctx, run.ProjectID)
	if err != nil {
		return uuid.Nil, false, err
	}
	id, err := q.InsertFinding(ctx, db.InsertFindingParams{
		RunID: run.ID, Number: number, Fingerprint: verdict.Fingerprint, Profile: verdict.Profile, File: verdict.File,
		Category: verdict.Category, Function: verdict.Function,
	})
	return id, true, err
}

// writeOccurrence writes a verdict as the run holds it, with its votes, each field as the result wrote it.
func writeOccurrence(ctx context.Context, q *db.Queries, run Run, finding uuid.UUID, list string, position int, v verdictV1) error {
	line, keptVotes, totalVotes := column(v.Line), column(v.KeptVotes), column(v.TotalVotes)
	id, err := q.InsertOccurrence(ctx, db.InsertOccurrenceParams{
		RunID: run.ID, FindingID: finding, List: list, Position: column(int64(position)), VerdictID: &v.ID, Line: &line,
		CitedLine: columnOf(v.CitedLine), Category: &v.Category, Rule: v.Rule, Summary: v.Summary, Evidence: &v.Evidence,
		EvidenceRow: columnOf(v.EvidenceRow), QuoteMatched: &v.QuoteMatched, FoundBy: rawOrNil(v.FoundBy),
		TestCoverage: v.TestCoverage, KeptVotes: &keptVotes, TotalVotes: &totalVotes, Confidence: v.Confidence,
		RelatedCode: rawOrNil(v.RelatedCode), Function: v.Function,
	})
	if err != nil {
		return err
	}
	if len(v.Votes) == 0 {
		return nil
	}
	votes := make([]voteRow, len(v.Votes))
	for i, vote := range v.Votes {
		votes[i] = voteRow{
			Position: i, Lens: vote.Angle, Error: vote.Error, Failure: rawOrNil(vote.Failure),
			RelatedCode: columnOf(vote.RelatedCode), QuotesRelatedCode: vote.QuotesRelatedCode,
		}
		if vote.Vote != nil {
			votes[i].Keep, votes[i].Reasoning = vote.Vote.Keep, &vote.Vote.Reasoning
		}
		if vote.Keep != nil {
			votes[i].Keep = *vote.Keep
		}
	}
	raw, err := marshal(votes)
	if err != nil {
		return err
	}
	return q.InsertVotes(ctx, db.InsertVotesParams{OccurrenceID: id, Votes: raw})
}

// readFamily reads the verdicts of a document with the adapter of the family of the release that wrote
// it: the manifest maps each release to one. A family that no adapter reads is an error, never a
// result half read.
func readFamily(ctx context.Context, q *db.Queries, run Run, doc map[string]any) error {
	switch run.Family {
	case familyV1:
		decoded, err := decodeV1(doc)
		if err != nil {
			return fmt.Errorf("reading the verdicts of run #%d as the family %s: %w", run.Number, run.Family, err)
		}
		return readV1(ctx, q, run, decoded)
	default:
		return fmt.Errorf("run #%d is of the family %q, which no adapter reads", run.Number, run.Family)
	}
}
