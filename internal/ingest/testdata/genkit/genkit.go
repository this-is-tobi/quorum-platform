// Package genkit is the skeleton the result generators beside it share: gen, which writes the result the ingest's
// timing test uploads, and gen-hostile, which writes the one the browser suite does. Each is a command of its own, whose
// output is a function of nothing but its inputs; what they have in common is the frame of a result of the first
// release (a verdict with its votes, the meta of one profile), the encoding of the document, and the command's
// own main. A directory named testdata is no package of `./...`, so the module's build, vet and lint never reach
// it: it is built by the command that imports it.
package genkit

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
)

// Object is a JSON object, whose keys the encoder writes sorted.
type Object = map[string]any

// Lenses are the angles of the panel, in the order a result lists their votes.
var Lenses = []string{"reachability", "impact", "defenses"}

// Run is a generator's main: it reads its flag, renders, and writes the file, or says why it could not and exits 1.
func Run(name, defaultOutput string, render func() ([]byte, error)) {
	out := flag.String("o", defaultOutput, "the file to write")
	flag.Parse()
	data, err := render()
	if err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, name+":", err)
		os.Exit(1)
	}
}

// Beside is the path of a file of the directory the caller's source file is in, up by `up` directories, wherever the
// command is run from; fallback is what a build with no source path answers.
func Beside(fallback string, up int, elements ...string) string {
	_, file, _, ok := runtime.Caller(1)
	if !ok {
		return fallback
	}
	parts := append([]string{filepath.Dir(file)}, slices.Repeat([]string{".."}, up)...)
	return filepath.Join(append(parts, elements...)...)
}

// Encode is the document as JSON with its keys sorted, no character escaped for HTML, and a final line break.
func Encode(doc Object) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(doc); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Vote is one lens's vote on a verdict.
func Vote(angle string, keep bool, reasoning string) Object {
	return Object{
		"angle":   angle,
		"vote":    Object{"keep": keep, "reasoning": reasoning},
		"error":   nil,
		"failure": nil,
	}
}

// Verdict is one voted verdict of the security profile, as the result writes it. A field left empty is not written.
type Verdict struct {
	ID          string
	Fingerprint string
	File        string
	Line        int
	Category    string
	Summary     string
	Evidence    string
	FoundBy     Object
	Function    string
	// Confidence is the kept verdicts' alone.
	Confidence string
	KeptVotes  int
	Votes      []Object
}

// Object is the verdict as the result holds it.
func (v Verdict) Object() Object {
	out := Object{
		"id":           v.ID,
		"fingerprint":  v.Fingerprint,
		"profile":      "security",
		"file":         v.File,
		"line":         v.Line,
		"category":     v.Category,
		"summary":      v.Summary,
		"evidence":     v.Evidence,
		"evidenceRow":  1,
		"quoteMatched": true,
		"foundBy":      v.FoundBy,
		"keptVotes":    v.KeptVotes,
		"totalVotes":   len(v.Votes),
		"votes":        v.Votes,
	}
	if v.Function != "" {
		out["function"] = v.Function
	}
	if v.Confidence != "" {
		out["confidence"] = v.Confidence
	}
	return out
}

// Meta is the meta of a result of one security profile, run by the provider `local` on `example-model`.
type Meta struct {
	Version    string
	StartedAt  string
	DurationMs int
	// Research and Stages are the profile's counts and its stages' times.
	Research Object
	Stages   Object
	// Files are the files its coverage lists, each once and reviewed, whatever order they come in.
	Files []string
	// Reports are the scanner reports the candidates cite.
	Reports []Object
}

// Object is the meta as the result holds it.
func (m Meta) Object() Object {
	files := slices.Clone(m.Files)
	slices.Sort(files)
	coverage := make([]Object, len(files))
	for i, file := range files {
		coverage[i] = Object{"file": file, "status": "reviewed"}
	}
	provider := Object{"id": "local", "model": "example-model"}
	reports := m.Reports
	if reports == nil {
		reports = []Object{}
	}
	return Object{
		"version":    m.Version,
		"startedAt":  m.StartedAt,
		"durationMs": m.DurationMs,
		"source": Object{
			"kind":         "range",
			"base":         strings.Repeat("1", 40),
			"mergeBase":    strings.Repeat("2", 40),
			"head":         strings.Repeat("3", 40),
			"objectFormat": "sha1",
		},
		"settings": nil,
		"profiles": Object{
			"security": Object{
				"providers": Object{
					"research": provider,
					"lenses":   Object{"reachability": provider, "impact": provider, "defenses": provider},
				},
				"policy":          Object{"high": 3, "medium": 2, "low": 1},
				"failOn":          "high",
				"gating":          false,
				"invalidFindings": 0,
				"rules":           Object{"listed": 0, "sent": 0},
				"invalidRules":    0,
				"research":        m.Research,
				"stages":          m.Stages,
				"coverage":        coverage,
			},
		},
		"calls":      Object{},
		"incomplete": []Object{},
		"leftOut":    []Object{},
		"flags":      []Object{},
		"context": Object{
			"documents": []Object{},
			"reports":   reports,
		},
		"adaptations": []Object{},
	}
}
