package contracts

import (
	"sort"
	"unicode/utf8"
)

// The words of the checks of a settings record, which a result keeps whole and the platform
// serves back: what a provider's record may hold is a rule of the contract, and the checks of it
// are the ones that keep a key, a base URL or a command out of what is stored.
const (
	wordsField       = "is no field a provider's record holds"
	wordsShape       = "is not the shape a provider's record writes it in"
	wordsExtraString = "holds strings and keys of at most 64 code points"
	wordsExtraDepth  = "nests at most 4 levels of objects and arrays"
	wordsExtraValues = "holds at most 64 values in each entry, each object and array counted as one"
	wordsEntries     = "holds at most 256 entries"
)

const (
	// maxEntries is the most entries a record or a list of the settings holds.
	maxEntries = 256
	// maxText is the most UTF-16 units a string of the settings holds.
	maxText = 4096
	// extraString, extraDepth and extraValues are the bounds of an extraBody entry.
	extraString = 64
	extraDepth  = 4
	extraValues = 64
	// redacted is what a record writes for the value of a header or a query.
	redacted = "[redacted]"
)

// utf16Len is the length of a string as JavaScript counts it, in UTF-16 units: a character
// outside the Basic Multilingual Plane is two. A schema counts code points, quorum counts these.
func utf16Len(s string) int {
	if len(s) <= 1 {
		return len(s)
	}
	n := 0
	for _, r := range s {
		n++
		if r >= 0x10000 {
			n++
		}
	}
	return n
}

// isText is a string of at most 4096 UTF-16 units: a string of the settings record.
func isText(v any) bool {
	s, ok := v.(string)
	return ok && utf16Len(s) <= maxText
}

func isNumber(v any) bool { _, ok := v.(float64); return ok }

// isRedactedTable is a record of headers or of a query: every key a text and every value the
// word that stands for one.
func isRedactedTable(v any) bool {
	table, ok := asObject(v)
	if !ok {
		return false
	}
	for key, value := range table {
		if utf16Len(key) > maxText || value != redacted {
			return false
		}
	}
	return true
}

// isAuth is the way a provider authenticates: a word, or the header it sends and its prefix.
func isAuth(v any) bool {
	if isText(v) {
		return true
	}
	auth, ok := asObject(v)
	if !ok || !isText(auth["header"]) {
		return false
	}
	for key, value := range auth {
		if key != "header" && (key != "prefix" || !isText(value)) {
			return false
		}
	}
	return true
}

// providerFields are the fields a provider's record holds, each with the shape it is written
// in, which providerView of quorum writes for a result: the provider as --print-config prints it,
// less its origin, command, args and apiKey. A field outside the list is refused, so no record can
// hold a base URL or a key.
var providerFields = map[string]func(any) bool{
	"implements":       func(v any) bool { return v == "Provider" },
	"preset":           isText,
	"protocol":         isText,
	"model":            isText,
	"contextTokens":    isNumber,
	"auth":             isAuth,
	"headers":          isRedactedTable,
	"query":            isRedactedTable,
	"extraBody":        func(v any) bool { _, ok := asObject(v); return ok },
	"structuredOutput": isText,
	"temperature":      func(v any) bool { return v == nil || isNumber(v) },
	"maxTokens":        isNumber,
	"maxTokensField":   isText,
	"thinking":         isText,
	"systemPrompt":     isText,
	"stream":           func(v any) bool { _, ok := v.(bool); return ok },
	"timeoutMs":        isNumber,
	"stallTimeoutMs":   isNumber,
	"retries":          isNumber,
}

// eachProvider visits the provider records of meta.settings.providers, by key.
func eachProvider(doc obj, visit func(key string, record obj)) {
	providers, _ := asObject(get(doc, "meta", "settings", "providers"))
	for _, key := range sortedKeys(providers) {
		if record, ok := asObject(providers[key]); ok {
			visit(key, record)
		}
	}
}

func sortedKeys(o obj) []string {
	keys := make([]string, 0, len(o))
	for key := range o {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// checkEntries: a record of the settings holds at most 256 entries: the providers, the profiles,
// a provider's record, its headers, its query, its extraBody and each object and list inside it, and
// a profile's lenses and its reply budgets for votes. So do meta.budgets and each profile's
// meta.budgets.<id>.lenses, which quorum's reader holds to the bound of the settings record's maps
// and no JSON Schema states: a review never wrote more, since it runs at most 256 profiles of at
// most 256 lenses each, so the bound is one of every release the platform reads.
func checkEntries(doc obj) []place {
	settings := at("meta", "settings")
	var found []place
	over := func(location []string, v any) {
		switch x := v.(type) {
		case obj:
			if len(x) > maxEntries {
				found = append(found, place{location, wordsEntries})
			}
		case []any:
			if len(x) > maxEntries {
				found = append(found, place{location, wordsEntries})
			}
		}
	}
	over(with(settings, "providers"), get(doc, "meta", "settings", "providers"))
	over(with(settings, "profiles"), get(doc, "meta", "settings", "profiles"))
	eachProvider(doc, func(key string, record obj) {
		base := with(settings, "providers", key)
		over(base, record)
		over(with(base, "headers"), record["headers"])
		over(with(base, "query"), record["query"])
		if tooMany(record["extraBody"]) {
			found = append(found, place{with(base, "extraBody"), wordsEntries})
		}
	})
	profiles, _ := asObject(get(doc, "meta", "settings", "profiles"))
	for _, id := range sortedKeys(profiles) {
		base := with(settings, "profiles", id)
		over(with(base, "lenses"), get(profiles[id], "lenses"))
		over(with(base, "replyTokens", "votes"), get(profiles[id], "replyTokens", "votes"))
	}
	budgets := at("meta", "budgets")
	byProfile, _ := asObject(get(doc, "meta", "budgets"))
	over(budgets, byProfile)
	for _, id := range sortedKeys(byProfile) {
		over(with(budgets, id, "lenses"), get(byProfile[id], "lenses"))
	}
	return found
}

// tooMany says whether an extraBody, or an object or a list inside it, holds more than 256
// entries.
func tooMany(v any) bool {
	switch x := v.(type) {
	case obj:
		if len(x) > maxEntries {
			return true
		}
		for _, item := range x {
			if tooMany(item) {
				return true
			}
		}
	case []any:
		if len(x) > maxEntries {
			return true
		}
		for _, item := range x {
			if tooMany(item) {
				return true
			}
		}
	}
	return false
}

// checkProviders: each field of a provider's record is one the record holds, in its shape. A
// field's problem is placed at the field, and an unknown field's at the record: a path never
// repeats the name of a field a person wrote.
func checkProviders(doc obj) []place {
	var found []place
	eachProvider(doc, func(key string, record obj) {
		base := with(at("meta", "settings", "providers"), key)
		for _, name := range sortedKeys(record) {
			shape, known := providerFields[name]
			switch {
			case !known:
				found = append(found, place{base, wordsField})
			case !shape(record[name]):
				found = append(found, place{with(base, name), wordsShape})
			}
		}
	})
	return found
}

// extraProblems are the ways an extraBody entry may break its bounds.
type extraProblems struct{ text, deep bool }

// scan reads a value of an extraBody, with levels more of objects and arrays allowed under it.
func (p *extraProblems) scan(v any, levels int) {
	switch x := v.(type) {
	case string:
		if !shortText(x) {
			p.text = true
		}
	case obj:
		if levels == 0 {
			p.deep = true
			return
		}
		for key, item := range x {
			if !shortText(key) {
				p.text = true
			}
			p.scan(item, levels-1)
		}
	case []any:
		if levels == 0 {
			p.deep = true
			return
		}
		for _, item := range x {
			p.scan(item, levels-1)
		}
	}
}

// shortText is a string of an extraBody as the rule bounds it: at most 64 code points and, as
// quorum looks first, at most 128 UTF-16 units. A code point is at most four bytes, so a string of
// more than 256 is over the bound without being counted.
func shortText(s string) bool {
	if len(s) > extraString*utf8.UTFMax {
		return false
	}
	return utf16Len(s) <= 2*extraString && utf8.RuneCountInString(s) <= extraString
}

// valuesOf counts the values of an entry: each object and array one, and each member another.
// It stops counting once the entry is over the bound.
func valuesOf(v any, budget *int) {
	*budget--
	if *budget < 0 {
		return
	}
	switch x := v.(type) {
	case obj:
		for _, item := range x {
			valuesOf(item, budget)
		}
	case []any:
		for _, item := range x {
			valuesOf(item, budget)
		}
	}
}

// checkExtraBodies: each entry of a provider's extraBody holds at most 64 values, nests at most
// four levels, and each string and key of it is at most 64 code points. The problems are told in
// that order of precedence, strings and keys first, so a document that breaks two is refused for the
// same one whatever order its keys are read in.
func checkExtraBodies(doc obj) []place {
	var found []place
	eachProvider(doc, func(key string, record obj) {
		extra, ok := asObject(record["extraBody"])
		if !ok {
			return
		}
		var problems extraProblems
		tooBig := false
		for name, entry := range extra {
			if !shortText(name) {
				problems.text = true
			}
			problems.scan(entry, extraDepth)
			budget := extraValues
			valuesOf(entry, &budget)
			tooBig = tooBig || budget < 0
		}
		where := with(at("meta", "settings", "providers"), key, "extraBody")
		switch {
		case problems.text:
			found = append(found, place{where, wordsExtraString})
		case problems.deep:
			found = append(found, place{where, wordsExtraDepth})
		case tooBig:
			found = append(found, place{where, wordsExtraValues})
		}
	})
	return found
}
