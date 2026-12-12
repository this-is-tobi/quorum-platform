package ingest_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// The cross-checks' words, as the contracts page lists the rules: each is quorum's own where
// quorum words it, and one test row holds each.
const (
	wordsProfile      = "must be a profile of the result"
	wordsConfidence   = "is held by a kept finding alone"
	wordsNoConfidence = "is missing: a kept finding holds a confidence"
	wordsReport       = "must name a report of the finding's profile in meta.context.reports"
	wordsScanner      = "is a scanner's alone: the finder's discarded findings are withheld"
	wordsID           = "must be a full commit id of its object format: 40 lowercase hexadecimal characters for sha1, 64 for sha256"
	wordsLocalID      = wordsID + ", or null when nothing is committed"
	wordsOrigin       = "a document of origin repository has a path and a commit, and no other origin has either"
	wordsMissing      = "a document that is missing has no bytes, no hash and no rules"
	wordsKind         = "a document of kind rules holds rules, its count of rules, and no other kind holds rules"
	wordsLines        = "is held by a coverage report alone, and by every one"
	wordsScannerOnly  = "is held by a scanner report alone"
	wordsOneProfile   = "holds an entry for each profile the review ran, so it is never empty"
	wordsField        = "is no field a provider's record holds"
	wordsShape        = "is not the shape a provider's record writes it in"
	wordsExtraString  = "holds strings and keys of at most 64 code points"
	wordsExtraDepth   = "nests at most 4 levels of objects and arrays"
	wordsExtraValues  = "holds at most 64 values in each entry, each object and array counted as one"
	wordsEntries      = "holds at most 256 entries"
	wordsRank         = "must end in a rank of at most 9007199254740991, the safe integer quorum writes"
)

func wordsLength(max int) string {
	return fmt.Sprintf("holds at most %d characters, counted in UTF-16 units", max)
}

func wordsKeyLength(max int) string {
	return fmt.Sprintf("holds keys of at most %d characters, counted in UTF-16 units", max)
}

// astral is n characters outside the Basic Multilingual Plane, which a schema counts once and
// quorum twice.
func astral(n int) string { return strings.Repeat(string(rune(0x1F600)), n) }

// setting is a bound of the settings record: a value and where it came from.
func setting(value int) map[string]any {
	return map[string]any{"value": float64(value), "origin": "default"}
}

// provider is a provider's record as quorum writes it for a result: every field the record holds.
func provider() map[string]any {
	return map[string]any{
		"implements": "Provider", "preset": "example", "protocol": "chat", "model": "example-model",
		"contextTokens": 32000.0, "auth": "bearer", "headers": map[string]any{"X-Example": "[redacted]"},
		"query": map[string]any{}, "extraBody": map[string]any{"seed": 1.0}, "structuredOutput": "json",
		"temperature": nil, "maxTokens": 4096.0, "maxTokensField": "max_tokens", "thinking": "off",
		"systemPrompt": "a prompt", "stream": false, "timeoutMs": 60000.0, "stallTimeoutMs": 30000.0, "retries": 2.0,
	}
}

// settingsOf is a settings record that holds the providers and the profiles given.
func settingsOf(providers, profiles map[string]any) map[string]any {
	return map[string]any{
		"runtime": map[string]any{"name": "bun", "version": "1.4.5", "platform": "linux", "arch": "x64"},
		"strict":  false, "concurrency": "auto", "exclude": []any{},
		"partTokens": setting(30000), "maxFindings": setting(20), "findingsCap": setting(100),
		"maxScannerIssues": setting(100), "maxReviewTokens": setting(1000000), "reviewTimeoutMs": setting(3600000),
		"providers": providers, "profiles": profiles,
	}
}

func hash() string { return "sha256:" + strings.Repeat("a", 64) }

// profileSettings is what one profile ran with.
func profileSettings(lenses, votes map[string]any) map[string]any {
	return map[string]any{
		"research": "local", "lenses": lenses,
		"prompts":  map[string]any{"research": hash(), "vote": hash()},
		"findings": 20.0, "replyTokens": map[string]any{"votes": votes},
	}
}

func withProvider(edit func(record map[string]any)) func(doc map[string]any) {
	return func(doc map[string]any) {
		record := provider()
		edit(record)
		put(doc, settingsOf(map[string]any{"local": record}, map[string]any{}), "meta", "settings")
	}
}

func withExtraBody(extra map[string]any) func(doc map[string]any) {
	return withProvider(func(record map[string]any) { record["extraBody"] = extra })
}

// nested is an object n levels deep, a scalar at its bottom.
func nested(n int) any {
	if n == 0 {
		return 1.0
	}
	return map[string]any{"k": nested(n - 1)}
}

func listOf(n int) []any {
	list := make([]any, n)
	for i := range list {
		list[i] = float64(i)
	}
	return list
}

// entries is n records of the key and the value the function makes.
func entries(n int, value func(i int) any) map[string]any {
	out := make(map[string]any, n)
	for i := range n {
		out[fmt.Sprintf("k%d", i)] = value(i)
	}
	return out
}

// scannerFinding is the verdict a scanner proposed, which cites the report at the index.
func scannerFinding(report int) map[string]any {
	return map[string]any{"kind": "scanner", "report": float64(report), "scanner": "example-scanner", "ruleId": "r-1", "level": "note"}
}

func sarifReport(profile string) map[string]any {
	return map[string]any{"format": "sarif", "profile": profile, "scanner": "example-scanner", "status": "read", "problems": []any{}}
}

func repositoryDocument() map[string]any {
	return map[string]any{
		"profile": "code-review", "kind": "guidelines", "origin": "repository", "path": "GUIDELINES.md",
		"commit": strings.Repeat("a", 40), "sha256": strings.Repeat("b", 64), "status": "read", "bytes": 10.0,
		"removed": map[string]any{"characters": 0.0, "comments": 0.0, "entities": 0.0},
	}
}

func documentOf(edit func(d map[string]any)) func(doc map[string]any) {
	return func(doc map[string]any) {
		d := repositoryDocument()
		edit(d)
		put(doc, []any{d}, "meta", "context", "documents")
	}
}

func reportsOf(reports ...map[string]any) func(doc map[string]any) {
	return func(doc map[string]any) {
		list := make([]any, len(reports))
		for i, r := range reports {
			list[i] = r
		}
		put(doc, list, "meta", "context", "reports")
	}
}

var coverageLines = map[string]any{
	"changedFiles": 1.0, "measuredFiles": 1.0, "covered": 1.0, "partial": 0.0, "zero": 0.0,
	"notMeasured": 0.0, "unmapped": 0.0, "unreadable": 0.0,
}

func TestEveryCrossCheckRefusesInItsWords(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	const prov = "meta.settings.providers.local"

	cases := []struct {
		name  string
		file  string
		edit  func(doc map[string]any)
		path  string
		words string
	}{
		// The profile of every verdict and every gap.
		{"a kept verdict names no profile of the result", "minimal.json", func(d map[string]any) { put(d, "other", "kept", 0, "profile") }, "kept.0.profile", wordsProfile},
		{"a discarded verdict names no profile of the result", "minimal.json", func(d map[string]any) {
			v := clone(t, at(d, "kept", 0)).(map[string]any)
			remove(v, "confidence")
			v["profile"] = "other"
			put(d, []any{v}, "discarded")
		}, "discarded.0.profile", wordsProfile},
		{"an unreviewed verdict names no profile of the result", "minimal.json", func(d map[string]any) {
			v := clone(t, at(d, "kept", 0)).(map[string]any)
			remove(v, "confidence")
			v["profile"] = "other"
			put(d, []any{v}, "unreviewed")
		}, "unreviewed.0.profile", wordsProfile},
		{"a gap names no profile of the result", "minimal.json", func(d map[string]any) {
			put(d, []any{map[string]any{"profile": "other", "reason": "vote-failed", "detail": "gone"}}, "meta", "incomplete")
		}, "meta.incomplete.0.profile", wordsProfile},

		// Confidence on kept verdicts alone.
		{"a discarded verdict holds a confidence", "minimal.json", func(d map[string]any) {
			put(d, []any{clone(t, at(d, "kept", 0))}, "discarded")
		}, "discarded.0.confidence", wordsConfidence},
		{"an unreviewed verdict holds a confidence", "minimal.json", func(d map[string]any) {
			put(d, []any{clone(t, at(d, "kept", 0))}, "unreviewed")
		}, "unreviewed.0.confidence", wordsConfidence},
		{"a kept verdict holds none", "minimal.json", func(d map[string]any) { remove(d, "kept", 0, "confidence") }, "kept.0.confidence", wordsNoConfidence},

		// A scanner's report of its own profile.
		{"a scanner's verdict cites a report that is not there", "minimal.json", func(d map[string]any) {
			put(d, scannerFinding(0), "kept", 0, "foundBy")
		}, "kept.0.foundBy.report", wordsReport},
		{"a scanner's verdict cites a report past the list", "minimal.json", func(d map[string]any) {
			put(d, scannerFinding(3), "kept", 0, "foundBy")
			reportsOf(sarifReport("code-review"))(d)
		}, "kept.0.foundBy.report", wordsReport},
		{"a scanner's verdict cites the report of another profile", "minimal.json", func(d map[string]any) {
			put(d, clone(t, at(d, "meta", "profiles", "code-review")), "meta", "profiles", "security")
			put(d, scannerFinding(0), "kept", 0, "foundBy")
			reportsOf(sarifReport("security"))(d)
		}, "kept.0.foundBy.report", wordsReport},
		{"a scanner's verdict cites a coverage report, which has no profile", "minimal.json", func(d map[string]any) {
			put(d, scannerFinding(0), "kept", 0, "foundBy")
			reportsOf(map[string]any{"format": "lcov", "status": "read", "problems": []any{}, "lines": coverageLines})(d)
		}, "kept.0.foundBy.report", wordsReport},

		// A public view's discarded verdicts the scanner's.
		{"a public view lists a discarded verdict of the finder", "public-view.json", func(d map[string]any) {
			put(d, map[string]any{"kind": "model"}, "discarded", 0, "foundBy")
		}, "discarded.0.foundBy.kind", wordsScanner},

		// Source ids by objectFormat.
		{"a range's head is no commit id", "minimal.json", func(d map[string]any) { put(d, "abc", "meta", "source", "head") }, "meta.source.head", wordsID},
		{"a range's base holds a capital", "minimal.json", func(d map[string]any) { put(d, strings.Repeat("A", 40), "meta", "source", "base") }, "meta.source.base", wordsID},
		{"a sha256 repository with ids of 40 digits", "minimal.json", func(d map[string]any) { put(d, "sha256", "meta", "source", "objectFormat") }, "meta.source.base", wordsID},
		{"a sha1 repository with ids of 64 digits", "minimal.json", func(d map[string]any) {
			put(d, strings.Repeat("1", 64), "meta", "source", "mergeBase")
		}, "meta.source.mergeBase", wordsID},
		{"a local source's head is no commit id", "minimal.json", func(d map[string]any) {
			put(d, map[string]any{"kind": "local", "head": "zz", "objectFormat": "sha1"}, "meta", "source")
		}, "meta.source.head", wordsLocalID},
		{"a staged source's head is a short id", "minimal.json", func(d map[string]any) {
			put(d, map[string]any{"kind": "staged", "head": "abc1234", "objectFormat": "sha1"}, "meta", "source")
		}, "meta.source.head", wordsLocalID},
		{"a paths source's commit is no commit id", "minimal.json", func(d map[string]any) {
			put(d, map[string]any{"kind": "paths", "commit": "main", "paths": []any{"src"}, "skips": false, "objectFormat": "sha1"}, "meta", "source")
		}, "meta.source.commit", wordsID},

		// A context document's origin, status and kind.
		{"a repository document with no path or commit", "minimal.json", documentOf(func(d map[string]any) {
			delete(d, "path")
			delete(d, "commit")
		}), "meta.context.documents.0.origin", wordsOrigin},
		{"a repository document with a path and no commit", "minimal.json", documentOf(func(d map[string]any) { delete(d, "commit") }), "meta.context.documents.0.origin", wordsOrigin},
		{"a document of the config with a path", "minimal.json", documentOf(func(d map[string]any) {
			d["origin"] = "config"
			delete(d, "commit")
		}), "meta.context.documents.0.origin", wordsOrigin},
		{"a missing document with bytes", "minimal.json", documentOf(func(d map[string]any) { d["status"] = "missing" }), "meta.context.documents.0.status", wordsMissing},
		{"a missing document with a hash", "minimal.json", documentOf(func(d map[string]any) {
			d["status"] = "missing"
			d["bytes"] = 0.0
		}), "meta.context.documents.0.status", wordsMissing},
		{"a rules document with no count of rules", "minimal.json", documentOf(func(d map[string]any) { d["kind"] = "rules" }), "meta.context.documents.0.kind", wordsKind},
		{"a document of guidelines with a count of rules", "minimal.json", documentOf(func(d map[string]any) { d["rules"] = 2.0 }), "meta.context.documents.0.kind", wordsKind},

		// A report's fields by format.
		{"a coverage report with no lines", "minimal.json", reportsOf(map[string]any{"format": "lcov", "status": "read", "problems": []any{}}), "meta.context.reports.0.lines", wordsLines},
		{"a scanner report with lines", "minimal.json", func(d map[string]any) {
			r := sarifReport("code-review")
			r["lines"] = coverageLines
			reportsOf(r)(d)
		}, "meta.context.reports.0.lines", wordsLines},
		{"a coverage report with a profile", "minimal.json", reportsOf(map[string]any{
			"format": "lcov", "profile": "code-review", "status": "read", "problems": []any{}, "lines": coverageLines,
		}), "meta.context.reports.0.profile", wordsScannerOnly},
		{"a coverage report with issues", "minimal.json", reportsOf(map[string]any{
			"format": "lcov", "status": "read", "problems": []any{}, "lines": coverageLines,
			"issues": map[string]any{
				"listed": 0.0, "used": 0.0, "fileLevel": 0.0, "held": 0.0, "unmapped": 0.0, "notInChange": 0.0,
				"leftOut": 0.0, "unchanged": 0.0, "capped": 0.0, "skipped": 0.0, "unreadable": 0.0,
			},
		}), "meta.context.reports.0.issues", wordsScannerOnly},

		// At least one profile.
		{"a result with no profile", "minimal.json", func(d map[string]any) {
			put(d, map[string]any{}, "meta", "profiles")
			put(d, []any{}, "kept")
		}, "meta.profiles", wordsOneProfile},

		// A provider record's fields: no base URL, origin, command, argument or key.
		{"a provider record holding a key and a base URL", "minimal.json", withProvider(func(r map[string]any) {
			r["apiKey"] = "CANARY-api-key"
			r["baseUrl"] = "https://gateway.example.com"
		}), prov, wordsField},
		{"a provider record holding an origin", "minimal.json", withProvider(func(r map[string]any) { r["origin"] = "config" }), prov, wordsField},
		{"a provider record holding a command", "minimal.json", withProvider(func(r map[string]any) { r["command"] = "run" }), prov, wordsField},
		{"a provider record holding arguments", "minimal.json", withProvider(func(r map[string]any) { r["args"] = []any{"--key", "CANARY"} }), prov, wordsField},
		{"a header whose value is not redacted", "minimal.json", withProvider(func(r map[string]any) {
			r["headers"] = map[string]any{"Authorization": "CANARY-token"}
		}), prov + ".headers", wordsShape},
		{"a query whose value is not redacted", "minimal.json", withProvider(func(r map[string]any) {
			r["query"] = map[string]any{"key": "CANARY-token"}
		}), prov + ".query", wordsShape},
		{"a field of the wrong type", "minimal.json", withProvider(func(r map[string]any) { r["contextTokens"] = "a lot" }), prov + ".contextTokens", wordsShape},
		{"an implements that is no Provider", "minimal.json", withProvider(func(r map[string]any) { r["implements"] = "Other" }), prov + ".implements", wordsShape},
		{"a text of 4097 characters", "minimal.json", withProvider(func(r map[string]any) { r["model"] = strings.Repeat("m", 4097) }), prov + ".model", wordsShape},
		{"an auth object with a field more", "minimal.json", withProvider(func(r map[string]any) {
			r["auth"] = map[string]any{"header": "X-Key", "value": "CANARY"}
		}), prov + ".auth", wordsShape},
		{"a temperature that is a string", "minimal.json", withProvider(func(r map[string]any) { r["temperature"] = "hot" }), prov + ".temperature", wordsShape},
		{"an extraBody that is no record", "minimal.json", withProvider(func(r map[string]any) { r["extraBody"] = []any{1.0} }), prov + ".extraBody", wordsShape},

		// An extraBody's bounds.
		{"an extraBody string of 65 code points", "minimal.json", withExtraBody(map[string]any{"a": strings.Repeat("x", 65)}), prov + ".extraBody", wordsExtraString},
		{"an extraBody string of 65 astral characters", "minimal.json", withExtraBody(map[string]any{"a": astral(65)}), prov + ".extraBody", wordsExtraString},
		{"an extraBody key of 65 code points", "minimal.json", withExtraBody(map[string]any{strings.Repeat("k", 65): 1.0}), prov + ".extraBody", wordsExtraString},
		{"an extraBody nested five levels", "minimal.json", withExtraBody(map[string]any{"a": nested(5)}), prov + ".extraBody", wordsExtraDepth},
		{"an extraBody entry of 65 values", "minimal.json", withExtraBody(map[string]any{"a": listOf(64)}), prov + ".extraBody", wordsExtraValues},
		{"an extraBody entry of 65 values among objects", "minimal.json", withExtraBody(map[string]any{
			"a": map[string]any{"x": listOf(32), "y": listOf(31)},
		}), prov + ".extraBody", wordsExtraValues},

		// 256 entries a record.
		{"257 providers", "minimal.json", func(d map[string]any) {
			put(d, settingsOf(entries(257, func(int) any { return provider() }), map[string]any{}), "meta", "settings")
		}, "meta.settings.providers", wordsEntries},
		{"257 profiles of settings", "minimal.json", func(d map[string]any) {
			put(d, settingsOf(map[string]any{}, entries(257, func(int) any { return profileSettings(map[string]any{}, map[string]any{}) })), "meta", "settings")
		}, "meta.settings.profiles", wordsEntries},
		{"257 fields in a provider's record", "minimal.json", withProvider(func(r map[string]any) {
			for i := range 257 {
				r[fmt.Sprintf("f%d", i)] = 1.0
			}
		}), prov, wordsEntries},
		{"257 headers", "minimal.json", withProvider(func(r map[string]any) {
			r["headers"] = entries(257, func(int) any { return "[redacted]" })
		}), prov + ".headers", wordsEntries},
		{"257 queries", "minimal.json", withProvider(func(r map[string]any) {
			r["query"] = entries(257, func(int) any { return "[redacted]" })
		}), prov + ".query", wordsEntries},
		{"257 entries in an extraBody", "minimal.json", withExtraBody(entries(257, func(int) any { return 1.0 })), prov + ".extraBody", wordsEntries},
		{"257 entries in an object of an extraBody", "minimal.json", withExtraBody(map[string]any{
			"a": entries(257, func(int) any { return 1.0 }),
		}), prov + ".extraBody", wordsEntries},
		{"257 entries in a list of an extraBody", "minimal.json", withExtraBody(map[string]any{"a": listOf(257)}), prov + ".extraBody", wordsEntries},
		{"257 lenses of a profile", "minimal.json", func(d map[string]any) {
			lens := map[string]any{"provider": "local", "question": hash()}
			put(d, settingsOf(map[string]any{}, map[string]any{
				"code-review": profileSettings(entries(257, func(int) any { return lens }), map[string]any{}),
			}), "meta", "settings")
		}, "meta.settings.profiles.code-review.lenses", wordsEntries},
		{"257 reply budgets of a profile", "minimal.json", func(d map[string]any) {
			put(d, settingsOf(map[string]any{}, map[string]any{
				"code-review": profileSettings(map[string]any{}, entries(257, func(int) any { return 1.0 })),
			}), "meta", "settings")
		}, "meta.settings.profiles.code-review.replyTokens.votes", wordsEntries},

		// Lengths in UTF-16 units, where the schema counts code points.
		{"a summary of 300 astral characters", "minimal.json", func(d map[string]any) { put(d, astral(300), "kept", 0, "summary") }, "kept.0.summary", wordsLength(500)},
		{"an evidence of 1100 astral characters", "minimal.json", func(d map[string]any) { put(d, astral(1100), "kept", 0, "evidence") }, "kept.0.evidence", wordsLength(2000)},
		{"a category of 41 astral characters", "minimal.json", func(d map[string]any) { put(d, astral(41), "kept", 0, "category") }, "kept.0.category", wordsLength(80)},
		{"a scanner's name of 33 astral characters", "minimal.json", func(d map[string]any) {
			f := scannerFinding(0)
			f["scanner"] = astral(33)
			put(d, f, "kept", 0, "foundBy")
			reportsOf(sarifReport("code-review"))(d)
		}, "kept.0.foundBy.scanner", wordsLength(64)},
		{"a model's name of 51 astral characters", "minimal.json", func(d map[string]any) {
			put(d, map[string]any{"example": map[string]any{
				"model": "m", "served": []any{map[string]any{"model": astral(51), "calls": 1.0}},
			}}, "meta", "calls")
		}, "meta.calls.example.served.0.model", wordsLength(100)},
		{"a settings string of 2049 astral characters", "minimal.json", func(d map[string]any) {
			s := settingsOf(map[string]any{}, map[string]any{})
			put(s, astral(2049), "runtime", "name")
			put(d, s, "meta", "settings")
		}, "meta.settings.runtime.name", wordsLength(4096)},
		{"a provider's key of 2049 astral characters", "minimal.json", func(d map[string]any) {
			put(d, settingsOf(map[string]any{astral(2049): map[string]any{}}, map[string]any{}), "meta", "settings")
		}, "meta.settings.providers", wordsKeyLength(4096)},
		{"a document's path of 2049 astral characters", "minimal.json", documentOf(func(d map[string]any) { d["path"] = astral(2049) }), "meta.context.documents.0.path", wordsLength(4096)},

		// A fingerprint's rank, which quorum writes as a safe integer.
		{"a fingerprint's rank past 2^53-1", "minimal.json", func(d map[string]any) {
			put(d, "0123456789abcdef:9007199254740992", "kept", 0, "fingerprint")
		}, "kept.0.fingerprint", wordsRank},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.upload("alpha", variant(t, tc.file, tc.edit))

			requireProblem(t, rec, 422, "upload.not-valid", notValid("0.18.0", tc.path, tc.words))
			if strings.Contains(rec.Body.String(), "CANARY") {
				t.Errorf("the refusal %q repeats what the result held", rec.Body)
			}
			if strings.Contains(e.Logs.String(), "CANARY") {
				t.Errorf("the log repeats what the result held: %s", e.Logs)
			}
		})
	}
	if n := e.count("select count(*) from runs"); n != 0 {
		t.Errorf("the refused results left %d runs, want none", n)
	}
}

func TestWhatQuorumWritesIsNotRefusedByACrossCheck(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	cases := []struct {
		name string
		file string
		edit func(doc map[string]any)
	}{
		{"a complete settings record with a provider of every field", "minimal.json", func(d map[string]any) {
			lens := map[string]any{"provider": "local", "question": hash(), "testCoverage": true, "relatedCode": true}
			put(d, settingsOf(map[string]any{"local": provider(), "research": provider()}, map[string]any{
				"code-review": profileSettings(map[string]any{"real": lens}, map[string]any{"real": nil, "introduced": 1000.0}),
			}), "meta", "settings")
		}},
		{"a provider whose auth is an object", "minimal.json", withProvider(func(r map[string]any) {
			r["auth"] = map[string]any{"header": "X-Key", "prefix": "Key "}
		})},
		{"an extraBody nested four levels", "minimal.json", withExtraBody(map[string]any{"a": nested(4)})},
		{"an extraBody entry of exactly 64 values", "minimal.json", withExtraBody(map[string]any{"a": listOf(63)})},
		{"an extraBody string of exactly 64 code points", "minimal.json", withExtraBody(map[string]any{"a": strings.Repeat("x", 64), strings.Repeat("k", 64): astral(64)})},
		{"256 headers", "minimal.json", withProvider(func(r map[string]any) { r["headers"] = entries(256, func(int) any { return "[redacted]" }) })},
		{"256 providers", "minimal.json", func(d map[string]any) {
			put(d, settingsOf(entries(256, func(int) any { return provider() }), map[string]any{}), "meta", "settings")
		}},
		{"a summary of exactly 500 UTF-16 units", "minimal.json", func(d map[string]any) { put(d, astral(250), "kept", 0, "summary") }},
		{"a local source with no head", "minimal.json", func(d map[string]any) {
			put(d, map[string]any{"kind": "local", "head": nil, "objectFormat": "sha1"}, "meta", "source")
		}},
		{"a source of a diff", "minimal.json", func(d map[string]any) { put(d, map[string]any{"kind": "diff"}, "meta", "source") }},
		{"a sha256 source", "minimal.json", func(d map[string]any) {
			put(d, map[string]any{"kind": "range", "base": strings.Repeat("1", 64), "mergeBase": strings.Repeat("2", 64), "head": strings.Repeat("3", 64), "objectFormat": "sha256"}, "meta", "source")
		}},
		{"a scanner's verdict that cites its profile's report", "minimal.json", func(d map[string]any) {
			put(d, scannerFinding(1), "kept", 0, "foundBy")
			reportsOf(map[string]any{"format": "lcov", "status": "read", "problems": []any{}, "lines": coverageLines}, sarifReport("code-review"))(d)
		}},
		{"a document of rules that is missing", "minimal.json", documentOf(func(d map[string]any) {
			d["kind"], d["status"], d["bytes"], d["rules"] = "rules", "missing", 0.0, 0.0
			delete(d, "sha256")
		})},
		{"a document of rules that was read", "minimal.json", documentOf(func(d map[string]any) { d["kind"], d["rules"] = "rules", 12.0 })},
		{"a document of the profile with no path", "minimal.json", documentOf(func(d map[string]any) {
			d["origin"] = "profile"
			delete(d, "path")
			delete(d, "commit")
		})},
		{"a coverage report with its lines", "minimal.json", reportsOf(map[string]any{"format": "lcov", "status": "read", "problems": []any{}, "lines": coverageLines})},
		{"a fingerprint's rank of exactly 2^53-1", "minimal.json", func(d map[string]any) {
			put(d, "0123456789abcdef:9007199254740991", "kept", 0, "fingerprint")
		}},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Another result each time, so that none is the duplicate of another.
			body := variant(t, tc.file, func(d map[string]any) {
				tc.edit(d)
				put(d, float64(i+1), "meta", "durationMs")
			})

			rec := e.upload("alpha", body)

			if rec.Code != http.StatusCreated {
				t.Errorf("answered %d %q, want 201: quorum writes this", rec.Code, rec.Body)
			}
		})
	}
}

// budgetOf is what a review records of a profile's reply budgets, from quorum 0.19.0: its research's
// and its lenses'.
func budgetOf(lenses map[string]any) map[string]any {
	return map[string]any{
		"research": map[string]any{"provider": "local", "findings": 8.0, "findingsWithoutThinking": 12.0, "maxFindings": 50.0},
		"lenses":   lenses,
	}
}

// withBudgets is a result of quorum 0.20.0 whose meta.budgets are the ones given, the release whose
// reader bounds them.
func withBudgets(budgets map[string]any) func(doc map[string]any) {
	return func(doc map[string]any) {
		put(doc, "0.20.0", "meta", "version")
		put(doc, budgets, "meta", "budgets")
	}
}

func TestMetaBudgetsPastTheBoundsOfQuorumsReaderAreRefusedInTheWordsOfTheSettingsRecords(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	lens := func(int) any { return map[string]any{"provider": "local"} }
	const lenses = "meta.budgets.code-review.lenses"

	cases := []struct {
		name    string
		budgets map[string]any
		path    string
		words   string
	}{
		{"257 profiles", entries(257, func(int) any { return budgetOf(map[string]any{}) }), "meta.budgets", wordsEntries},
		{"257 lenses of a profile", map[string]any{"code-review": budgetOf(entries(257, lens))}, lenses, wordsEntries},
		{"257 lenses in two profiles, the first by key named", map[string]any{
			"security": budgetOf(entries(257, lens)), "code-review": budgetOf(entries(257, lens)),
		}, lenses, wordsEntries},
		{"257 profiles that hold 257 lenses each, the profiles named", func() map[string]any {
			return entries(257, func(int) any { return budgetOf(entries(257, lens)) })
		}(), "meta.budgets", wordsEntries},
		{"a profile of 4097 characters", map[string]any{strings.Repeat("p", 4097): budgetOf(map[string]any{})}, "meta.budgets", ""},
		{"a lens of 4097 characters", map[string]any{"code-review": budgetOf(map[string]any{strings.Repeat("l", 4097): lens(0)})}, lenses, ""},
		{"a profile of 2049 astral characters", map[string]any{astral(2049): budgetOf(map[string]any{})}, "meta.budgets", wordsKeyLength(4096)},
		{"a lens of 2049 astral characters", map[string]any{"code-review": budgetOf(map[string]any{astral(2049): lens(0)})}, lenses, wordsKeyLength(4096)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.upload("alpha", variant(t, "minimal.json", withBudgets(tc.budgets)))

			requireProblem(t, rec, 422, "upload.not-valid", notValid("0.20.0", tc.path, tc.words))
		})
	}
	if n := e.count("select count(*) from runs"); n != 0 {
		t.Errorf("the refused results left %d runs, want none", n)
	}
}

func TestMetaBudgetsWithinTheBoundsOfQuorumsReaderAreRead(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	lens := func(int) any { return map[string]any{"provider": "local"} }

	cases := []struct {
		name    string
		budgets map[string]any
	}{
		{"256 profiles", entries(256, func(int) any { return budgetOf(map[string]any{}) })},
		{"256 lenses of a profile", map[string]any{"code-review": budgetOf(entries(256, lens))}},
		{"a profile and a lens of 4096 characters", map[string]any{
			strings.Repeat("p", 4096): budgetOf(map[string]any{strings.Repeat("l", 4096): lens(0)}),
		}},
		{"a profile and a lens of 2048 astral characters, 4096 UTF-16 units", map[string]any{
			astral(2048): budgetOf(map[string]any{astral(2048): lens(0)}),
		}},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Another result each time, so that none is the duplicate of another.
			rec := e.upload("alpha", variant(t, "minimal.json", func(d map[string]any) {
				withBudgets(tc.budgets)(d)
				put(d, float64(i+1), "meta", "durationMs")
			}))

			if rec.Code != http.StatusCreated {
				t.Errorf("answered %d %q, want 201: quorum writes this", rec.Code, rec.Body)
			}
		})
	}
}
