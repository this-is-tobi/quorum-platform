package exports

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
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

// noise is some 700 characters that no compression makes much smaller.
func noise(i int) string {
	var raw []byte
	for k := range 16 {
		sum := sha256.Sum256(fmt.Appendf(nil, "%d:%d", i, k))
		raw = append(raw, sum[:]...)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

type file struct {
	Runs []struct {
		Results []struct {
			Level      string
			Properties struct{ Finding int }
		}
		Properties struct{ LeftOut map[string]int }
	}
}

// write is the file of a project, with what is read back from it.
func write(t *testing.T, in contents) (Document, file) {
	t.Helper()
	doc, err := sarif(in)
	if err != nil {
		t.Fatal(err)
	}
	var read file
	if err := json.Unmarshal(doc.Bytes, &read); err != nil {
		t.Fatal(err)
	}
	return doc, read
}

// held says whether a file cut at a bound holds the first findings, the error among them, and counts every other as left out.
func held(t *testing.T, doc Document, read file, inAll int) {
	t.Helper()
	results, left := read.Runs[0].Results, read.Runs[0].Properties.LeftOut["over-bounds"]
	if len(results)+left != inAll || left == 0 || doc.Results != len(results) || doc.LeftOut != left {
		t.Errorf("of %d findings the file holds %d and says it left out %d, and is recorded as %d and %d", inAll, len(results), left, doc.Results, doc.LeftOut)
	}
	if results[0].Level != "error" || results[len(results)-1].Properties.Finding != len(results) {
		t.Errorf("the file begins with the level %s and ends with finding %d of %d, want the first findings in their order",
			results[0].Level, results[len(results)-1].Properties.Finding, len(results))
	}
}

// asGitHubSendsIt is how many bytes a file is once github/codeql-action/upload-sarif zipped it, with a hash of the cited line of
// each result, which it adds.
func asGitHubSendsIt(t *testing.T, content []byte) int {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(content, &doc); err != nil {
		t.Fatal(err)
	}
	for i, r := range doc["runs"].([]any)[0].(map[string]any)["results"].([]any) {
		r.(map[string]any)["partialFingerprints"].(map[string]any)["primaryLocationLineHash"] = digest(-i)[:16] + ":1"
	}
	sent, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, err := w.Write(sent); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Len()
}

func TestTheSARIFStaysWithinGitHubsBounds(t *testing.T) {
	t.Run("results", func(t *testing.T) {
		doc, read := write(t, made(maxResults, 25_010, func(int) string { return "A claim." }))

		held(t, doc, read, 25_010)
		if doc.Results != 25_000 {
			t.Errorf("the file holds %d results, want the 25,000 GitHub takes", doc.Results)
		}
	})

	// The shorter the claims, the more results a file of the size holds, and the more GitHub's action adds to it.
	for name, claim := range map[string]func(int) string{
		"size, of long claims":  noise,
		"size, of short claims": func(i int) string { return noise(i)[:480] },
	} {
		t.Run(name, func(t *testing.T) {
			doc, read := write(t, made(maxResults, maxResults, claim))

			held(t, doc, read, maxResults)
			if size := asGitHubSendsIt(t, doc.Bytes); size > 10_000_000 || size < 9_400_000 {
				t.Errorf("with %d results the file is %d bytes gzipped as GitHub's action sends it, want it to end short of 10,000,000", doc.Results, size)
			}
		})
	}
}

// Text that zips to nothing is held to what the platform keeps in memory: 1,000 characters nobody sees are 8,000 written out.
func TestTheSARIFStaysWithinThePlatformsMemory(t *testing.T) {
	doc, read := write(t, made(9_000, 9_000, func(int) string { return strings.Repeat(string(rune(0x200B)), 1000) }))

	held(t, doc, read, 9_000)
	if size := len(doc.Bytes); size > 64<<20+1000 || size < 60<<20 {
		t.Errorf("the file is %d bytes, want it to end at 64 MiB", size)
	}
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
