// Command gen writes run-c-size.json, the result the ingest's timing test uploads: the size of
// the third run of quorum's real-bug suite, synthetic and neutral, valid against the vendored
// 0.18.0 result schema. It holds 133 voted verdicts of the security profile, 61 kept, 66
// discarded and 6 unreviewed, three votes each.
//
// The output is a function of nothing but this file: a fixed seed and no clock, so running it
// again writes the same bytes, which a test checks. Run it from anywhere:
//
//	go run ./internal/ingest/testdata/gen
//
// A directory named testdata is no package of `./...`, so the module's build, vet and lint never
// reach it: it is run by name.
package main

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/this-is-tobi/quorum-platform/internal/ingest/testdata/genkit"
)

const (
	kept       = 61
	discarded  = 66
	unreviewed = 6
)

var (
	areas = []string{"auth", "billing", "cache", "config", "db", "export", "files", "jobs", "mail", "net"}
	names = []string{"loader", "parser", "router", "session", "store", "token", "upload", "worker"}

	categories = []string{
		"injection", "path-traversal", "weak-compare", "unchecked-input", "unsafe-deserialization",
		"open-redirect", "missing-auth", "hardcoded-value", "resource-leak", "race-condition",
	}
	functions = []string{
		"loadItems", "parseBody", "routeRequest", "openSession", "readStore", "checkToken",
		"saveUpload", "runWorker", "buildQuery", "sendMail", "fetchPage", "writeExport",
	}

	reasons = []string{
		"The value reaches the call without passing through a check, so the branch can be taken.",
		"The code that calls this function is reachable from a request in the normal flow.",
		"The effect of the call is real and is not limited to the process that makes it.",
		"A check earlier in the flow already rejects the value before it gets here.",
		"The function is only called with values the program builds itself.",
		"Nothing in the changed code shows that the value is ever controlled from outside.",
	}
)

func main() {
	genkit.Run("gen", genkit.Beside("run-c-size.json", 1, "run-c-size.json"), render)
}

type object = genkit.Object

// render is the result as the bytes written: JSON with its keys sorted, and a final line break.
func render() ([]byte, error) {
	rng := rand.New(rand.NewPCG(18, 133))
	g := &generator{rng: rng, fingerprints: map[string]bool{}, files: map[string]bool{}}

	doc := object{
		"kept":       g.list(kept, "kept"),
		"discarded":  g.list(discarded, "discarded"),
		"unreviewed": g.list(unreviewed, "unreviewed"),
	}
	doc["meta"] = g.meta()
	return genkit.Encode(doc)
}

type generator struct {
	rng          *rand.Rand
	fingerprints map[string]bool
	files        map[string]bool
	count        int
}

func (g *generator) pick(from []string) string { return from[g.rng.IntN(len(from))] }

func (g *generator) file() string {
	file := fmt.Sprintf("src/%s/%s.ts", g.pick(areas), g.pick(names))
	g.files[file] = true
	return file
}

// fingerprint is a hash of 16 hexadecimal characters nobody used yet, and the rank 1.
func (g *generator) fingerprint() string {
	for {
		fp := fmt.Sprintf("%016x:1", g.rng.Uint64())
		if !g.fingerprints[fp] {
			g.fingerprints[fp] = true
			return fp
		}
	}
}

func (g *generator) list(n int, which string) []object {
	items := make([]object, n)
	for i := range items {
		items[i] = g.verdict(which)
	}
	return items
}

// evidence is rows of a diff around the cited row: one added line among its context.
func (g *generator) evidence(function string) string {
	rows := []string{
		fmt.Sprintf(" export function %s(input) {", function),
		fmt.Sprintf("+  const value = read(input.%s);", g.pick(names)),
		fmt.Sprintf("   return handle(value, %d);", g.rng.IntN(90)+1),
		" }",
	}
	return strings.Join(rows, "\n")
}

func (g *generator) votes(which string) ([]object, int) {
	keeps := 0
	votes := make([]object, len(genkit.Lenses))
	for i, lens := range genkit.Lenses {
		var vote object
		switch which {
		case "kept":
			// Two or three of the three keep it.
			keep := i < 2 || g.rng.IntN(2) == 0
			vote = g.vote(lens, keep)
			if keep {
				keeps++
			}
		case "discarded":
			// None or one of the three keeps it.
			keep := i == 2 && g.rng.IntN(4) == 0
			vote = g.vote(lens, keep)
			if keep {
				keeps++
			}
		default:
			vote = object{"angle": lens, "vote": nil, "error": "the provider did not answer in time", "failure": object{"kind": "timeout"}}
		}
		votes[i] = vote
	}
	return votes, keeps
}

func (g *generator) vote(lens string, keep bool) object {
	return genkit.Vote(lens, keep, g.pick(reasons))
}

func (g *generator) verdict(which string) object {
	g.count++
	function := g.pick(functions)
	evidence := g.evidence(function)
	votes, keeps := g.votes(which)
	v := genkit.Verdict{
		ID:          fmt.Sprintf("%012x", 0xc0de00000000+g.count),
		Fingerprint: g.fingerprint(),
		File:        g.file(),
		Line:        g.rng.IntN(400) + 1,
		Category:    g.pick(categories),
		Summary:     fmt.Sprintf("The function %s passes a value it was given to a call without a check.", function),
		Evidence:    evidence,
		FoundBy:     object{"kind": "model"},
		Function:    function,
		KeptVotes:   keeps,
		Votes:       votes,
	}
	if which == "kept" {
		v.Confidence = map[int]string{3: "high", 2: "medium"}[keeps]
	}
	return v.Object()
}

func (g *generator) meta() object {
	files := make([]string, 0, len(g.files))
	for file := range g.files {
		files = append(files, file)
	}
	return genkit.Meta{
		Version:    "0.18.0",
		StartedAt:  "2026-11-30T12:00:00.000Z",
		DurationMs: 1_380_000,
		Research:   object{"parts": 24, "listed": 133, "panel": 133, "capped": 0, "saturated": 0},
		Stages:     object{"research": 610_000, "dedup": 4_000, "panel": 760_000},
		Files:      files,
	}.Object()
}
