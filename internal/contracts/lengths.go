package contracts

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

// A schema counts a string's maxLength in code points, as the specification says, and quorum
// counts the UTF-16 units of the string, which are two for a character outside the Basic Multilingual
// Plane: a string of such characters may pass the schema at a length quorum refuses. So each place
// of a schema that bounds a string, or the keys of a record, is read from the vendored schema
// itself, and the documents' strings there are counted again as quorum counts them: a release
// that changes a bound is read with its own, and none is written twice.

type stepKind int

const (
	// stepProperty is the value of a named key of an object.
	stepProperty stepKind = iota
	// stepItem is any item of a list.
	stepItem
	// stepValue is the value of any key of an object, which a schema names additionalProperties.
	stepValue
)

type step struct {
	kind stepKind
	name string
}

// lengthSite is a place that a schema bounds: a string, or, with keys, the keys of the record at
// the place.
type lengthSite struct {
	steps []step
	max   int
	keys  bool
}

// lengthSitesOf reads the places of a schema, as decoded with its numbers kept as text, that
// bound a string or the keys of a record. A branch of an anyOf, a oneOf or an allOf is read as the
// place it is under, since the document holds one value there.
func lengthSitesOf(schema any) []lengthSite {
	var sites []lengthSite
	walkSchema(schema, nil, &sites)
	return sites
}

func bound(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		i, err := strconv.Atoi(n.String())
		return i, err == nil
	case float64:
		return int(n), true
	}
	return 0, false
}

func extend(steps []step, next step) []step {
	return append(append(make([]step, 0, len(steps)+1), steps...), next)
}

func walkSchema(node any, steps []step, out *[]lengthSite) {
	schema, ok := node.(map[string]any)
	if !ok {
		return
	}
	if max, ok := bound(schema["maxLength"]); ok {
		*out = append(*out, lengthSite{steps: steps, max: max})
	}
	if names, ok := schema["propertyNames"].(map[string]any); ok {
		if max, ok := bound(names["maxLength"]); ok {
			*out = append(*out, lengthSite{steps: steps, max: max, keys: true})
		}
	}
	if properties, ok := schema["properties"].(map[string]any); ok {
		keys := make([]string, 0, len(properties))
		for key := range properties {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			walkSchema(properties[key], extend(steps, step{stepProperty, key}), out)
		}
	}
	walkSchema(schema["items"], extend(steps, step{kind: stepItem}), out)
	walkSchema(schema["additionalProperties"], extend(steps, step{kind: stepValue}), out)
	for _, keyword := range []string{"anyOf", "oneOf", "allOf"} {
		alternatives, _ := schema[keyword].([]any)
		for _, alternative := range alternatives {
			walkSchema(alternative, steps, out)
		}
	}
}

// visit calls fn with each value the steps lead to in the document, and the location of it.
func visit(node any, steps []step, location []string, fn func(location []string, value any)) {
	if len(steps) == 0 {
		fn(location, node)
		return
	}
	switch s := steps[0]; s.kind {
	case stepProperty:
		if o, ok := asObject(node); ok {
			if value, present := o[s.name]; present {
				visit(value, steps[1:], with(location, s.name), fn)
			}
		}
	case stepItem:
		if list, ok := asList(node); ok {
			for i, item := range list {
				visit(item, steps[1:], with(location, strconv.Itoa(i)), fn)
			}
		}
	case stepValue:
		if o, ok := asObject(node); ok {
			for key, value := range o {
				visit(value, steps[1:], with(location, key), fn)
			}
		}
	}
}

// checkLengths: every string a schema bounds, and every record whose keys it bounds, is within
// the bound counted in UTF-16 units.
func checkLengths(sites []lengthSite, doc obj) []place {
	var found []place
	for _, site := range sites {
		visit(doc, site.steps, nil, func(location []string, value any) {
			if site.keys {
				if record, ok := asObject(value); ok {
					for key := range record {
						if utf16Len(key) > site.max {
							found = append(found, place{location, fmt.Sprintf("holds keys of at most %d characters, counted in UTF-16 units", site.max)})
							break
						}
					}
				}
				return
			}
			if text, ok := value.(string); ok && utf16Len(text) > site.max {
				found = append(found, place{location, fmt.Sprintf("holds at most %d characters, counted in UTF-16 units", site.max)})
			}
		})
	}
	return found
}
