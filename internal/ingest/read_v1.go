package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/google/uuid"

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
	OccurrenceID      uuid.UUID       `json:"occurrence_id"`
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

// chunk is the most verdicts, or votes, one statement writes, so that no statement grows with the file.
const chunk = 500

// listedV1 is a verdict with the list and the position the result puts it at.
type listedV1 struct {
	verdictV1
	list     string
	position int
}

// findingRow is a finding a run is the first to see, as InsertFindings takes it.
type findingRow struct {
	ID          uuid.UUID `json:"id"`
	Number      int32     `json:"number"`
	Fingerprint string    `json:"fingerprint"`
	Profile     string    `json:"profile"`
	File        string    `json:"file"`
	Category    string    `json:"category"`
	Function    *string   `json:"function"`
}

// occurrenceRow is a verdict as InsertOccurrences takes it, each field as the result wrote it.
type occurrenceRow struct {
	ID           uuid.UUID       `json:"id"`
	FindingID    uuid.UUID       `json:"finding_id"`
	List         string          `json:"list"`
	Position     int32           `json:"position"`
	VerdictID    string          `json:"verdict_id"`
	Line         int32           `json:"line"`
	CitedLine    *int32          `json:"cited_line"`
	Category     string          `json:"category"`
	Rule         *string         `json:"rule"`
	Summary      string          `json:"summary"`
	Evidence     string          `json:"evidence"`
	EvidenceRow  *int32          `json:"evidence_row"`
	QuoteMatched bool            `json:"quote_matched"`
	FoundBy      json.RawMessage `json:"found_by,omitempty"`
	TestCoverage *string         `json:"test_coverage"`
	KeptVotes    int32           `json:"kept_votes"`
	TotalVotes   int32           `json:"total_votes"`
	Confidence   *string         `json:"confidence"`
	RelatedCode  json.RawMessage `json:"related_code,omitempty"`
	Function     *string         `json:"function"`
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
//
// The verdicts are written by sets, a chunk at a time: a statement for each is a round trip to the database
// for each, which a result of thousands spends its time on. The order of the rows that are locked is then
// the statements' own and not the verdicts', which nothing can meet: what else updates a finding holds the
// project's row first, as this transaction does.
func readV1(ctx context.Context, q *db.Queries, run Run, doc resultV1) error {
	// The first verdict of each fingerprint, which is the one written.
	firsts := make([]listedV1, 0, len(doc.Kept)+len(doc.Discarded)+len(doc.Unreviewed))
	seen := map[string]bool{}
	for _, list := range []struct {
		name     string
		verdicts []verdictV1
	}{{"kept", doc.Kept}, {"discarded", doc.Discarded}, {"unreviewed", doc.Unreviewed}} {
		for position, verdict := range list.verdicts {
			if !seen[verdict.Fingerprint] {
				seen[verdict.Fingerprint] = true
				firsts = append(firsts, listedV1{verdictV1: verdict, list: list.name, position: position})
			}
		}
	}
	// The fingerprints whose finding this run made.
	made := map[string]bool{}
	for verdicts := range slices.Chunk(firsts, chunk) {
		findings, err := touchFindings(ctx, q, run, verdicts)
		if err != nil {
			return err
		}
		if err := makeFindings(ctx, q, run, verdicts, findings, made); err != nil {
			return err
		}
		if err := writeOccurrences(ctx, q, run, verdicts, findings); err != nil {
			return err
		}
	}
	for _, verdict := range doc.Kept {
		run.summary.count(verdict.Profile, made[verdict.Fingerprint])
	}
	return nil
}

// touchFindings is the findings the run's project holds of the verdicts' fingerprints, by fingerprint, each
// of which the run now counts among the runs that found it. A fingerprint of a finding that was merged into
// another is still that finding's, and its occurrence is written as its own, since no occurrence moves: the
// finding it was merged into counts the run for it too, as the one that was found.
func touchFindings(ctx context.Context, q *db.Queries, run Run, verdicts []listedV1) (map[string]uuid.UUID, error) {
	fingerprints := make([]string, len(verdicts))
	functions := map[string]string{}
	for i, v := range verdicts {
		fingerprints[i] = v.Fingerprint
		if v.Function != nil {
			functions[v.Fingerprint] = *v.Function
		}
	}
	raw, err := marshal(functions)
	if err != nil {
		return nil, err
	}
	touched, err := q.TouchFindings(ctx, db.TouchFindingsParams{RunID: run.ID, Fingerprints: fingerprints, Functions: raw})
	if err != nil {
		return nil, err
	}
	findings := make(map[string]uuid.UUID, len(verdicts))
	// How many of the run's findings are aliases of each finding that was merged into.
	aliases := map[uuid.UUID]int{}
	for _, f := range touched {
		findings[f.Fingerprint] = f.ID
		if f.MergedInto != nil {
			aliases[*f.MergedInto]++
		}
	}
	if len(aliases) == 0 {
		return findings, nil
	}
	if raw, err = marshal(aliases); err != nil {
		return nil, err
	}
	return findings, q.TouchCanonicals(ctx, db.TouchCanonicalsParams{RunID: run.ID, Canonicals: slices.Collect(maps.Keys(aliases)), Aliases: raw})
}

// makeFindings makes a finding for each verdict whose fingerprint has none, numbered in the order of the
// verdicts, adds it to findings and marks its fingerprint in made.
func makeFindings(ctx context.Context, q *db.Queries, run Run, verdicts []listedV1, findings map[string]uuid.UUID, made map[string]bool) error {
	rows := make([]findingRow, 0, len(verdicts))
	for _, v := range verdicts {
		if _, held := findings[v.Fingerprint]; held {
			continue
		}
		row := findingRow{
			ID: uuid.New(), Fingerprint: v.Fingerprint, Profile: v.Profile, File: v.File, Category: v.Category, Function: v.Function,
		}
		rows = append(rows, row)
		findings[v.Fingerprint], made[v.Fingerprint] = row.ID, true
	}
	if len(rows) == 0 {
		return nil
	}
	first, err := q.TakeFindingNumbers(ctx, db.TakeFindingNumbersParams{ID: run.ProjectID, Count: column(int64(len(rows)))})
	if err != nil {
		return err
	}
	for i := range rows {
		rows[i].Number = first + column(int64(i))
	}
	raw, err := marshal(rows)
	if err != nil {
		return err
	}
	return q.InsertFindings(ctx, db.InsertFindingsParams{RunID: run.ID, Findings: raw})
}

// writeOccurrences writes each verdict as the run holds it, an occurrence of its finding, with its votes.
func writeOccurrences(ctx context.Context, q *db.Queries, run Run, verdicts []listedV1, findings map[string]uuid.UUID) error {
	occurrences := make([]occurrenceRow, len(verdicts))
	votes := make([]voteRow, 0, len(verdicts))
	for i, v := range verdicts {
		occurrences[i] = occurrenceRow{
			ID: uuid.New(), FindingID: findings[v.Fingerprint], List: v.list, Position: column(int64(v.position)), VerdictID: v.ID,
			Line: column(v.Line), CitedLine: columnOf(v.CitedLine), Category: v.Category, Rule: v.Rule, Summary: v.Summary,
			Evidence: v.Evidence, EvidenceRow: columnOf(v.EvidenceRow), QuoteMatched: v.QuoteMatched, FoundBy: rawOrNil(v.FoundBy),
			TestCoverage: v.TestCoverage, KeptVotes: column(v.KeptVotes), TotalVotes: column(v.TotalVotes), Confidence: v.Confidence,
			RelatedCode: rawOrNil(v.RelatedCode), Function: v.Function,
		}
		votes = append(votes, votesOf(occurrences[i].ID, v.Votes)...)
	}
	raw, err := marshal(occurrences)
	if err != nil {
		return err
	}
	if err := q.InsertOccurrences(ctx, db.InsertOccurrencesParams{RunID: run.ID, Occurrences: raw}); err != nil {
		return err
	}
	// A verdict holds several votes, so these are chunked by their own number.
	for cast := range slices.Chunk(votes, chunk) {
		if raw, err = marshal(cast); err != nil {
			return err
		}
		if err := q.InsertVotes(ctx, raw); err != nil {
			return err
		}
	}
	return nil
}

// votesOf is the votes of an occurrence as the table of votes takes them, in the order of the verdict's.
func votesOf(occurrence uuid.UUID, cast []voteV1) []voteRow {
	rows := make([]voteRow, len(cast))
	for i, vote := range cast {
		rows[i] = voteRow{
			OccurrenceID: occurrence, Position: i, Lens: vote.Angle, Error: vote.Error, Failure: rawOrNil(vote.Failure),
			RelatedCode: columnOf(vote.RelatedCode), QuotesRelatedCode: vote.QuotesRelatedCode,
		}
		if vote.Vote != nil {
			rows[i].Keep, rows[i].Reasoning = vote.Vote.Keep, &vote.Vote.Reasoning
		}
		if vote.Keep != nil {
			rows[i].Keep = *vote.Keep
		}
	}
	return rows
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
