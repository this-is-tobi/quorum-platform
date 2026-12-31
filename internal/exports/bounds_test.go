package exports

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// made is a project of n findings, the first an error and the others notes, each with the claim made of its number, and no database.
func made(n, inAll int, claim func(i int) string) contents {
	place := map[uuid.UUID]int{}
	in := contents{project: "alpha", exporter: "quorum-platform", failOn: map[string]string{"code-review": "high"}}
	in.chosen = db.ExportedFindingsRow{InAll: int32(inAll), Profiles: []string{"code-review"}}
	for i := range n {
		id := uuid.New()
		place[id] = i
		in.chosen.Findings = append(in.chosen.Findings, id)
		in.chosen.Levels = append(in.chosen.Levels, min(int32(i), 1)*2)
	}
	in.read = func(ids []uuid.UUID) ([]db.ExportedResultsRow, error) {
		rows := make([]db.ExportedResultsRow, len(ids))
		for i, id := range ids {
			rows[i] = db.ExportedResultsRow{
				Number: int32(place[id] + 1), Fingerprint: digest(place[id])[:16] + ":1", Profile: "code-review", File: "src/a.ts", List: "kept",
				Confidence: "high", Category: "logic-error", Summary: claim(place[id]), Line: 42, Votes: []byte("[]"), Judgement: "undecided",
			}
		}
		return rows, nil
	}
	return in
}

func digest(i int) string {
	sum := sha256.Sum256([]byte(strconv.Itoa(i)))
	return hex.EncodeToString(sum[:])
}

// A finding that is gone between two reads would shift every one after it to another's level: the file is not made.
func TestAFileIsNotMadeOfFewerFindingsThanItNames(t *testing.T) {
	in := made(3, 3, func(int) string { return "A claim." })
	all := in.read
	in.read = func(ids []uuid.UUID) ([]db.ExportedResultsRow, error) {
		rows, err := all(ids)
		return slices.Delete(rows, 1, 2), err
	}

	if doc, err := sarif(in); err == nil {
		t.Errorf("a file of %d results was made", doc.Results)
	}
}
