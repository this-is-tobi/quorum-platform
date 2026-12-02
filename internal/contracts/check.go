package contracts

import (
	"regexp"
	"strconv"
	"strings"
)

// The words of the cross-checks of the family v1. Quorum words the checks of a result in a few
// places, and the contracts page lists the rest as rules: each is a rule the document breaks,
// fixed words that never hold a value of the document.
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
	wordsRank         = "must end in a rank of at most 9007199254740991, the safe integer quorum writes"
)

// maxRank is the largest rank a fingerprint ends in: quorum writes it as a safe integer, 2^53-1.
const maxRank = 1<<53 - 1

// obj is a JSON object as encoding/json decodes it.
type obj = map[string]any

// place is where a check found a document wrong, and the rule it broke.
type place struct {
	location []string
	words    string
}

func at(location ...string) []string { return location }

func with(base []string, more ...string) []string {
	out := make([]string, 0, len(base)+len(more))
	return append(append(out, base...), more...)
}

func asObject(v any) (obj, bool) { o, ok := v.(obj); return o, ok }

func asList(v any) ([]any, bool) { l, ok := v.([]any); return l, ok }

func asString(v any) string { s, _ := v.(string); return s }

// get reads a value of nested objects, nil when any step is not there.
func get(v any, keys ...string) any {
	for _, key := range keys {
		o, ok := asObject(v)
		if !ok {
			return nil
		}
		v = o[key]
	}
	return v
}

func has(o obj, key string) bool { _, ok := o[key]; return ok }

// verdictLists are the three lists of verdicts a result holds, in the order it writes them.
var verdictLists = []string{"kept", "discarded", "unreviewed"}

// eachVerdict visits every verdict of the three lists, in order.
func eachVerdict(doc obj, visit func(list string, index int, verdict obj)) {
	for _, list := range verdictLists {
		items, _ := asList(doc[list])
		for i, item := range items {
			if verdict, ok := asObject(item); ok {
				visit(list, i, verdict)
			}
		}
	}
}

// checkV1 makes the checks that a schema of the family v1 cannot hold, in the order of the
// contracts page's list. The first check that finds something answers, with the smallest place
// it found, so that the same document is refused at the same place whatever order a map is read in.
func checkV1(r *release, view string, root any) error {
	doc, ok := asObject(root)
	if !ok {
		return &ValidationError{Words: "is no object"}
	}
	checks := []func(obj) []place{
		checkProfiles, checkConfidence, checkScanners,
		func(d obj) []place {
			if view == "public" {
				return checkPublicDiscarded(d)
			}
			return nil
		},
		checkSource, checkDocuments, checkReports, checkOneProfile, checkEntries, checkProviders, checkExtraBodies,
		func(d obj) []place { return checkLengths(r.lengths[view], d) },
		checkRanks,
	}
	for _, check := range checks {
		if found := check(doc); len(found) > 0 {
			first := found[0]
			for _, p := range found[1:] {
				if compareLocations(p.location, first.location) < 0 {
					first = p
				}
			}
			return &ValidationError{Path: Path(first.location), Words: first.words}
		}
	}
	return nil
}

// checkProfiles: every verdict and every gap names a profile of the result.
func checkProfiles(doc obj) []place {
	profiles, _ := asObject(get(doc, "meta", "profiles"))
	var found []place
	eachVerdict(doc, func(list string, i int, v obj) {
		if _, ok := profiles[asString(v["profile"])]; !ok {
			found = append(found, place{at(list, strconv.Itoa(i), "profile"), wordsProfile})
		}
	})
	gaps, _ := asList(get(doc, "meta", "incomplete"))
	for i, g := range gaps {
		if gap, ok := asObject(g); ok {
			if _, named := profiles[asString(gap["profile"])]; !named {
				found = append(found, place{at("meta", "incomplete", strconv.Itoa(i), "profile"), wordsProfile})
			}
		}
	}
	return found
}

// checkConfidence: a kept verdict alone has a confidence.
func checkConfidence(doc obj) []place {
	var found []place
	eachVerdict(doc, func(list string, i int, v obj) {
		switch held := has(v, "confidence"); {
		case held && list != "kept":
			found = append(found, place{at(list, strconv.Itoa(i), "confidence"), wordsConfidence})
		case !held && list == "kept":
			found = append(found, place{at(list, strconv.Itoa(i), "confidence"), wordsNoConfidence})
		}
	})
	return found
}

// checkScanners: a verdict a scanner found names a report of its own profile.
func checkScanners(doc obj) []place {
	reports, _ := asList(get(doc, "meta", "context", "reports"))
	var found []place
	eachVerdict(doc, func(list string, i int, v obj) {
		foundBy, _ := asObject(v["foundBy"])
		if foundBy["kind"] != "scanner" {
			return
		}
		index, isNumber := foundBy["report"].(float64)
		var report obj
		if isNumber && index >= 0 && index == float64(int(index)) && int(index) < len(reports) {
			report, _ = asObject(reports[int(index)])
		}
		if report == nil || asString(report["profile"]) != asString(v["profile"]) || !has(report, "profile") {
			found = append(found, place{at(list, strconv.Itoa(i), "foundBy", "report"), wordsReport})
		}
	})
	return found
}

// checkPublicDiscarded: a public view lists the scanner's discarded verdicts alone.
func checkPublicDiscarded(doc obj) []place {
	var found []place
	discarded, _ := asList(doc["discarded"])
	for i, item := range discarded {
		if get(item, "foundBy", "kind") != "scanner" {
			found = append(found, place{at("discarded", strconv.Itoa(i), "foundBy", "kind"), wordsScanner})
		}
	}
	return found
}

var objectIDs = map[string]*regexp.Regexp{
	"sha1":   regexp.MustCompile(`^[0-9a-f]{40}$`),
	"sha256": regexp.MustCompile(`^[0-9a-f]{64}$`),
}

// sourceIDs are the fields of each kind of source that hold a full commit id, as quorum's
// sourceIssues names them.
var sourceIDs = map[string][]string{
	"range":  {"base", "mergeBase", "head"},
	"local":  {"head"},
	"staged": {"head"},
	"paths":  {"commit"},
}

// checkSource: the ids of a range, local, staged or paths source are full commit ids of the
// source's objectFormat; a local or staged source's head may be null.
func checkSource(doc obj) []place {
	source, ok := asObject(get(doc, "meta", "source"))
	if !ok {
		return nil
	}
	kind := asString(source["kind"])
	fields, git := sourceIDs[kind]
	re, known := objectIDs[asString(source["objectFormat"])]
	if !git || !known {
		return nil
	}
	nullable := kind == "local" || kind == "staged"
	var found []place
	for _, field := range fields {
		id := source[field]
		if text, ok := id.(string); ok && re.MatchString(text) {
			continue
		}
		if nullable && id == nil && has(source, field) {
			continue
		}
		words := wordsID
		if nullable {
			words = wordsLocalID
		}
		found = append(found, place{at("meta", "source", field), words})
	}
	return found
}

// checkDocuments: a context document's origin, status and kind, which quorum's refinement
// holds as one, said as the three rules it is: the first a document breaks is the one told.
func checkDocuments(doc obj) []place {
	documents, _ := asList(get(doc, "meta", "context", "documents"))
	var found []place
	for i, item := range documents {
		d, ok := asObject(item)
		if !ok {
			continue
		}
		where := func(field string) []string { return at("meta", "context", "documents", strconv.Itoa(i), field) }
		repository := d["origin"] == "repository"
		hasPath, hasCommit := has(d, "path"), has(d, "commit")
		rules, _ := d["rules"].(float64)
		bytes, _ := d["bytes"].(float64)
		switch {
		case repository != (hasPath && hasCommit) || (!repository && (hasPath || hasCommit)):
			found = append(found, place{where("origin"), wordsOrigin})
		case d["status"] != "read" && (bytes != 0 || has(d, "sha256") || rules != 0):
			found = append(found, place{where("status"), wordsMissing})
		case (d["kind"] == "rules") != has(d, "rules"):
			found = append(found, place{where("kind"), wordsKind})
		}
	}
	return found
}

// checkReports: a context report's fields by its format: a coverage report holds its lines and
// neither a profile nor issues, and no other report holds lines.
func checkReports(doc obj) []place {
	reports, _ := asList(get(doc, "meta", "context", "reports"))
	var found []place
	for i, item := range reports {
		r, ok := asObject(item)
		if !ok {
			continue
		}
		where := func(field string) []string { return at("meta", "context", "reports", strconv.Itoa(i), field) }
		coverage := r["format"] == "lcov"
		switch {
		case coverage != has(r, "lines"):
			found = append(found, place{where("lines"), wordsLines})
		case coverage && has(r, "profile"):
			found = append(found, place{where("profile"), wordsScannerOnly})
		case coverage && has(r, "issues"):
			found = append(found, place{where("issues"), wordsScannerOnly})
		}
	}
	return found
}

// checkRanks: a fingerprint ends in a rank of at most 2^53-1, the safe integer quorum writes, which the
// schema's pattern leaves unbounded. A finding is keyed by its fingerprint, and the key of a fingerprint
// of any length is one an index of the database cannot hold.
func checkRanks(doc obj) []place {
	var found []place
	eachVerdict(doc, func(list string, i int, v obj) {
		_, rank, _ := strings.Cut(asString(v["fingerprint"]), ":")
		if n, err := strconv.ParseUint(rank, 10, 64); err != nil || n > maxRank {
			found = append(found, place{at(list, strconv.Itoa(i), "fingerprint"), wordsRank})
		}
	})
	return found
}

// checkOneProfile: meta.profiles holds an entry for each profile the review ran, so it is never
// empty.
func checkOneProfile(doc obj) []place {
	profiles, ok := asObject(get(doc, "meta", "profiles"))
	if ok && len(profiles) == 0 {
		return []place{{at("meta", "profiles"), wordsOneProfile}}
	}
	return nil
}
