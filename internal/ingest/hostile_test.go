package ingest_test

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// hostileInputs are the texts hostile.json must hold: the well-formed inputs of the vendored vectors, then
// the XSS corpus's, which the generator and the browser suite read from the same file.
func hostileInputs(t *testing.T) []string {
	t.Helper()
	read := func(path string, into any) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, into); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	var vectors struct {
		Format  string `json:"format"`
		Vectors []struct {
			Input      string `json:"input"`
			WellFormed bool   `json:"wellFormed"`
		} `json:"vectors"`
	}
	read(filepath.Join("..", "contracts", "quorum", "0.18.0", "inert-text.vectors.json"), &vectors)
	var corpus struct {
		Inputs []struct {
			Input string `json:"input"`
		} `json:"inputs"`
	}
	read(filepath.Join("testdata", "xss-corpus.json"), &corpus)

	var texts []string
	for _, v := range vectors.Vectors {
		if v.WellFormed {
			texts = append(texts, v.Input)
		}
	}
	for _, c := range corpus.Inputs {
		texts = append(texts, c.Input)
	}
	if len(texts) < 40 {
		t.Fatalf("found %d inputs, want the vectors and the corpus", len(texts))
	}
	return texts
}

func TestTheGeneratedHostileFixtureIsValidAndHoldsEveryInput(t *testing.T) {
	raw := fixtureBytes(t, "hostile.json")
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	texts := hostileInputs(t)

	t.Run("it is a result the vendored schema and the cross-checks accept", func(t *testing.T) {
		held := holding(t)
		if err := held.Validate("0.18.0", "full", doc); err != nil {
			t.Errorf("the schema refuses it: %v", err)
		}
		if err := held.Check("0.18.0", "full", doc); err != nil {
			t.Errorf("the cross-checks refuse it: %v", err)
		}
	})

	t.Run("every hidden character is written as an escape", func(t *testing.T) {
		body := strings.TrimSuffix(string(raw), "\n")
		for i := range len(body) {
			if body[i] < 0x20 || body[i] > 0x7E {
				t.Fatalf("byte %d of the file is 0x%02X: want printable ASCII alone, every other character escaped", i, body[i])
			}
		}
	})

	t.Run("a kept verdict holds each input in its summary, evidence, reasoning, file, scanner and rule id", func(t *testing.T) {
		kept := listAt(doc["kept"])
		if len(kept) != len(texts) {
			t.Fatalf("the fixture holds %d verdicts, want one for each of the %d inputs", len(kept), len(texts))
		}
		for i, text := range texts {
			v, _ := kept[i].(map[string]any)
			holds := map[string]string{
				"summary":   asString(v["summary"]),
				"file":      asString(v["file"]),
				"scanner":   asString(at(v, "foundBy", "scanner")),
				"ruleId":    asString(at(v, "foundBy", "ruleId")),
				"reasoning": asString(at(v, "votes", 0, "vote", "reasoning")),
			}
			for field, got := range holds {
				if got != text {
					t.Errorf("verdict %d: the %s is %q, want %q", i, field, got, text)
				}
			}
			if evidence := asString(v["evidence"]); !strings.Contains(evidence, "+"+text+"\n") {
				t.Errorf("verdict %d: the evidence %q does not hold %q as its cited row", i, evidence, text)
			}
			// PF28: a verdict's rule and category have shapes of their own, which hold no hostile text.
			if _, has := v["rule"]; has {
				t.Errorf("verdict %d names a rule, want none", i)
			}
			if category := asString(v["category"]); category != "unchecked-input" || utf8.RuneCountInString(category) > 80 {
				t.Errorf("verdict %d has the category %q, want the one plain word", i, category)
			}
		}
	})

	t.Run("the generator writes these bytes again", func(t *testing.T) {
		again := filepath.Join(t.TempDir(), "hostile.json")
		cmd := exec.CommandContext(background, "go", "run", "./testdata/gen-hostile", "-o", again)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go run ./testdata/gen-hostile: %v\n%s", err, out)
		}
		written, err := os.ReadFile(again)
		if err != nil {
			t.Fatal(err)
		}
		if string(written) != string(raw) {
			t.Error("the generator writes other bytes than the committed fixture: run go run ./internal/ingest/testdata/gen-hostile and commit its output")
		}
	})
}

func TestThePlatformReadsTheHostileFixtureAndStoresEachInputAsItDraws(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	texts := hostileInputs(t)

	rec := e.upload("alpha", fixtureBytes(t, "hostile.json"))

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
	}
	if kept, fresh, _, _ := profileCounts(t, rec.Body); int(kept) != len(texts) || int(fresh) != len(texts) {
		t.Errorf("the upload counts %v kept (%v new), want %d of each", kept, fresh, len(texts))
	}
	doc := fixture(t, "hostile.json")
	for i, raw := range listAt(doc["kept"]) {
		v, _ := raw.(map[string]any)
		// PF4: U+0000 is stored as the eight characters that draw as it does, the exact bytes staying in the run.
		want := strings.ReplaceAll(texts[i], "\x00", "<U+0000>")
		got := e.occurrence("alpha", 1, asString(v["fingerprint"]))
		if got == nil {
			t.Fatalf("verdict %d was not stored", i)
		}
		if got.Fields["summary"] != want {
			t.Errorf("verdict %d's summary is stored as %q, want %q", i, got.Fields["summary"], want)
		}
		if reasoning := asString(at(got.Votes, 0, "reasoning")); reasoning != want {
			t.Errorf("verdict %d's reasoning is stored as %q, want %q", i, reasoning, want)
		}
		if scanner := asString(at(got.Fields, "foundBy", "scanner")); scanner != want {
			t.Errorf("verdict %d's scanner is stored as %q, want %q", i, scanner, want)
		}
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
