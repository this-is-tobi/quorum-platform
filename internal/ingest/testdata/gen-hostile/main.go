// Command gen-hostile writes hostile.json, the result the browser suite uploads to prove that
// every text a result holds is drawn as text: a valid result of the first release the platform
// holds, with one kept verdict for each well-formed input of the vendored inert-text vectors and for
// each input of the XSS corpus (xss-corpus.json). A verdict holds its input in its summary, its
// evidence, its votes' reasoning, its file name, its scanner's name and its scanner's rule id, and
// none in its category or rule, whose shapes the schema pins (PF28).
//
// The output is a function of nothing but the vectors, the corpus and this file, so running it again
// writes the same bytes, which a test checks. Every character outside printable ASCII is written as a
// JSON escape, so that no hidden character sits in the file for an editor or a diff to hide. Run it
// from anywhere:
//
//	go run ./internal/ingest/testdata/gen-hostile
//
// A directory named testdata is no package of `./...`, so the module's build, vet and lint never
// reach it: it is run by name.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"
)

type object = map[string]any

// The caps of the schema the inputs must stay under, in characters: a scanner's name is the narrowest,
// and an input fills the summary, the file name and the rule id as well.
const scannerCap = 64

func main() {
	out := flag.String("o", defaultOutput(), "the file to write")
	flag.Parse()
	data, err := render(contractsDir(), corpusFile())
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen-hostile:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "gen-hostile:", err)
		os.Exit(1)
	}
}

// here is this directory, wherever the command is run from.
func here() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "."
	}
	return filepath.Dir(file)
}

func defaultOutput() string { return filepath.Join(here(), "..", "results", "hostile.json") }
func corpusFile() string    { return filepath.Join(here(), "..", "xss-corpus.json") }
func contractsDir() string  { return filepath.Join(here(), "..", "..", "..", "contracts", "quorum") }

type vector struct {
	Name       string `json:"name"`
	Input      string `json:"input"`
	WellFormed bool   `json:"wellFormed"`
}

// readJSON decodes the file into what.
func readJSON(path string, what any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, what); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// inputs are the texts of the first held release's vectors that a string can hold, then the corpus's.
// A vector whose text is no well-formed Unicode passes through Go and PostgreSQL as another text, so
// the platform's own unit tests keep it.
func inputs(contracts, corpus string) (release string, texts []string, err error) {
	var manifest struct {
		Versions []struct {
			Version string `json:"version"`
		} `json:"versions"`
	}
	if err := readJSON(filepath.Join(contracts, "manifest.json"), &manifest); err != nil {
		return "", nil, err
	}
	if len(manifest.Versions) == 0 {
		return "", nil, fmt.Errorf("the manifest holds no release")
	}
	release = manifest.Versions[0].Version

	var vectors struct {
		Format  string   `json:"format"`
		Vectors []vector `json:"vectors"`
	}
	if err := readJSON(filepath.Join(contracts, release, "inert-text.vectors.json"), &vectors); err != nil {
		return "", nil, err
	}
	if vectors.Format != "quorum-inert-text/1" {
		return "", nil, fmt.Errorf("the vectors are of the format %q, which this does not read", vectors.Format)
	}
	for _, v := range vectors.Vectors {
		if v.WellFormed {
			texts = append(texts, v.Input)
		}
	}

	var xss struct {
		Format string `json:"format"`
		Inputs []struct {
			Input string `json:"input"`
		} `json:"inputs"`
	}
	if err := readJSON(corpus, &xss); err != nil {
		return "", nil, err
	}
	if xss.Format != "quorum-platform-xss-corpus/1" {
		return "", nil, fmt.Errorf("the corpus is of the format %q, which this does not read", xss.Format)
	}
	for _, entry := range xss.Inputs {
		texts = append(texts, entry.Input)
	}

	for _, text := range texts {
		if !utf8.ValidString(text) || utf8.RuneCountInString(text) > scannerCap {
			return "", nil, fmt.Errorf("the input %q is no text of at most %d characters", text, scannerCap)
		}
	}
	return release, texts, nil
}

// render is the result as the bytes written: JSON with its keys sorted and every character outside
// printable ASCII escaped, and a final line break.
func render(contracts, corpus string) ([]byte, error) {
	release, texts, err := inputs(contracts, corpus)
	if err != nil {
		return nil, err
	}
	doc := object{
		"kept":       verdicts(texts),
		"discarded":  []object{},
		"unreviewed": []object{},
		"meta":       meta(release, texts),
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(doc); err != nil {
		return nil, err
	}
	return escaped(out.Bytes()), nil
}

// escaped writes every character of the encoded JSON that is not printable ASCII as a JSON escape,
// a pair of them for a character past the first plane. The encoder's closing line break is the one
// byte left alone.
func escaped(encoded []byte) []byte {
	var out bytes.Buffer
	for _, r := range string(bytes.TrimSuffix(encoded, []byte("\n"))) {
		switch {
		case r >= 0x20 && r < 0x7F:
			out.WriteRune(r)
		case r > 0xFFFF:
			r -= 0x10000
			fmt.Fprintf(&out, "\\u%04x\\u%04x", 0xD800+(r>>10), 0xDC00+(r&0x3FF))
		default:
			fmt.Fprintf(&out, "\\u%04x", r)
		}
	}
	out.WriteByte('\n')
	return out.Bytes()
}

var lenses = []string{"reachability", "impact", "defenses"}

// verdicts is one kept verdict for each text, found by a scanner, voted for by every lens.
func verdicts(texts []string) []object {
	list := make([]object, len(texts))
	for i, text := range texts {
		votes := make([]object, len(lenses))
		for j, lens := range lenses {
			votes[j] = object{
				"angle":   lens,
				"vote":    object{"keep": true, "reasoning": text},
				"error":   nil,
				"failure": nil,
			}
		}
		list[i] = object{
			"id":           fmt.Sprintf("%012x", 0x40c000000000+i),
			"fingerprint":  fmt.Sprintf("%016x:1", 0x4000000000000000+i),
			"profile":      "security",
			"file":         text,
			"line":         i + 1,
			"category":     "unchecked-input",
			"summary":      text,
			"evidence":     " context\n+" + text + "\n context",
			"evidenceRow":  1,
			"quoteMatched": true,
			"foundBy":      object{"kind": "scanner", "report": 0, "scanner": text, "ruleId": text, "level": "warning"},
			"confidence":   "high",
			"keptVotes":    len(lenses),
			"totalVotes":   len(lenses),
			"votes":        votes,
		}
	}
	return list
}

func meta(release string, texts []string) object {
	files := slices.Clone(texts)
	slices.Sort(files)
	coverage := make([]object, len(files))
	for i, file := range files {
		coverage[i] = object{"file": file, "status": "reviewed"}
	}
	provider := object{"id": "local", "model": "example-model"}
	return object{
		"version":    release,
		"startedAt":  "2026-12-01T12:00:00.000Z",
		"durationMs": 60_000,
		"source": object{
			"kind":         "range",
			"base":         strings.Repeat("1", 40),
			"mergeBase":    strings.Repeat("2", 40),
			"head":         strings.Repeat("3", 40),
			"objectFormat": "sha1",
		},
		"settings": nil,
		"profiles": object{
			"security": object{
				"providers": object{
					"research": provider,
					"lenses":   object{"reachability": provider, "impact": provider, "defenses": provider},
				},
				"policy":          object{"high": 3, "medium": 2, "low": 1},
				"failOn":          "high",
				"gating":          false,
				"invalidFindings": 0,
				"rules":           object{"listed": 0, "sent": 0},
				"invalidRules":    0,
				"research":        object{"parts": 1, "listed": len(texts), "panel": len(texts), "capped": 0, "saturated": 0},
				"stages":          object{"research": 30_000, "dedup": 1_000, "panel": 29_000},
				"coverage":        coverage,
			},
		},
		"calls":      object{},
		"incomplete": []object{},
		"leftOut":    []object{},
		"flags":      []object{},
		"context": object{
			"documents": []object{},
			// The scanner report the candidates cite (PF16): its profile is the verdicts'.
			"reports": []object{{"format": "sarif", "profile": "security", "scanner": "example-scanner", "status": "read", "problems": []any{}}},
		},
		"adaptations": []object{},
	}
}
