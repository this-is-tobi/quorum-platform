package contracts

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// ValidationError is where a document is not one a release writes, and, for a cross-check, why.
// It names a place and never a value: a refusal repeats nothing of the document.
type ValidationError struct {
	// Path is where the document is wrong, written as quorum writes the paths of its own
	// refusals: its segments joined with a dot, each key that is not a safe segment a star.
	Path string
	// Words is the cross-check's own words for what is wrong, empty when the schema refused the
	// document, which says only where.
	Words string
}

func (e *ValidationError) Error() string {
	where := e.Path
	if where == "" {
		where = "the top of the document"
	}
	if e.Words != "" {
		return where + ": " + e.Words
	}
	return where
}

// safeSegment is the keys a path prints as written: 1 to 64 ASCII letters, digits, underscores,
// dollars and hyphens, quorum's own rule. A record's keys are a person's text, and a pasted secret
// could be one.
var safeSegment = regexp.MustCompile(`^[\w$-]{1,64}$`)

// Path writes the location of a value as quorum's issuePath writes it: an index kept, a key that
// matches ^[\w$-]{1,64}$ kept whole, anything else a star. An index is a run of digits, which
// a key of that rule is too, so the segments of a validator, which are text, are read by the key's
// rule alone.
func Path(location []string) string {
	segments := make([]string, len(location))
	for i, segment := range location {
		if safeSegment.MatchString(segment) {
			segments[i] = segment
		} else {
			segments[i] = "*"
		}
	}
	return strings.Join(segments, ".")
}

// schemaOf is the schema a document is read with, of the release that reads version's results: the
// public view's when the view is public, else the result's.
func (c *Contracts) schemaOf(version, view string) (*release, *jsonschema.Schema, error) {
	r, ok := c.releaseFor(version)
	if !ok {
		return nil, nil, fmt.Errorf("contracts: no release held reads the results of %s", version)
	}
	schema, ok := r.schemas[view]
	if !ok {
		return nil, nil, fmt.Errorf("contracts: no view %q: the views are full and public", view)
	}
	return r, schema, nil
}

// Validate checks a document, decoded as encoding/json decodes it, against the schema of a release
// the platform reads and of the view ("full" or "public"). It answers a *ValidationError at the first leaf of the
// validator's cause tree in instance-location order, which is quorum's order of paths and no
// order a map has, so the same document is always refused at the same place.
func (c *Contracts) Validate(version, view string, doc any) error {
	_, schema, err := c.schemaOf(version, view)
	if err != nil {
		return err
	}
	return validate(schema, version, doc)
}

// CheckSuite holds a panel suite, as JSON, to the schema of the newest release held that has one, and answers as Validate does. The
// schema leaves some of quorum's rules to its code, which whoever writes a suite follows by itself.
func (c *Contracts) CheckSuite(suite []byte) error {
	if c != nil {
		for _, r := range slices.Backward(c.releases) {
			if r.suite == nil {
				continue
			}
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(suite))
			if err != nil {
				return fmt.Errorf("contracts: the suite is no JSON: %w", err)
			}
			return validate(r.suite, r.version, doc)
		}
	}
	return errors.New("contracts: no release held has " + PanelSuiteSchema)
}

func validate(schema *jsonschema.Schema, version string, doc any) error {
	err := schema.Validate(doc)
	if err == nil {
		return nil
	}
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return fmt.Errorf("contracts: validating a document against quorum %s: %w", version, err)
	}
	return &ValidationError{Path: Path(firstLeaf(invalid, doc))}
}

// firstLeaf is the instance location of the leaf of the cause tree that comes first by location.
// A leaf is an error with no cause under it: the rule that was broken, at the value that broke
// it. The validator walks an object's properties in no fixed order, so the leaves are sorted
// by their location, segment by segment, an index as a number and a key as text, and a location
// that is the start of another coming first.
//
// A key that breaks the rule of its record's propertyNames is placed at the record, and by the schema
// and not the validator: the validator keeps the place it names in a slice it goes on writing to, so
// that the place it gives for such an error is wherever it was last, and the key is checked as a value
// of its own, at no place at all.
func firstLeaf(root *jsonschema.ValidationError, doc any) []string {
	var best []string
	found := false
	consider := func(location []string) {
		if !found || compareLocations(location, best) < 0 {
			best, found = location, true
		}
	}
	var visit func(*jsonschema.ValidationError)
	visit = func(e *jsonschema.ValidationError) {
		if names, ok := e.ErrorKind.(*kind.PropertyNames); ok {
			records := recordsWithKey(doc, e.SchemaURL, names.Property)
			for _, record := range records {
				consider(record)
			}
			if len(records) == 0 {
				consider(nil)
			}
			return
		}
		if len(e.Causes) == 0 {
			consider(e.InstanceLocation)
			return
		}
		for _, cause := range e.Causes {
			visit(cause)
		}
	}
	visit(root)
	return best
}

// recordsWithKey is the places of the records of a document that hold a key, among those the
// propertyNames of a schema's location names: it follows the schema's pointer into the document,
// through every item of a list and every value of a record where the pointer names them, and keeps
// the objects it reaches that hold the key.
func recordsWithKey(doc any, schemaURL, key string) [][]string {
	_, pointer, _ := strings.Cut(schemaURL, "#")
	parts := strings.Split(pointer, "/")[1:]
	tokens := make([]string, 0, len(parts))
	for _, token := range parts {
		if unescaped, err := url.PathUnescape(token); err == nil {
			token = unescaped
		}
		tokens = append(tokens, strings.NewReplacer("~1", "/", "~0", "~").Replace(token))
	}
	if len(tokens) == 0 || tokens[len(tokens)-1] != "propertyNames" {
		return nil
	}
	var found [][]string
	followPointer(doc, tokens[:len(tokens)-1], nil, key, &found)
	return found
}

func followPointer(node any, tokens []string, location []string, key string, found *[][]string) {
	if len(tokens) == 0 {
		if record, ok := asObject(node); ok && has(record, key) {
			*found = append(*found, location)
		}
		return
	}
	switch tokens[0] {
	case "properties":
		if record, ok := asObject(node); ok && len(tokens) > 1 {
			if child, present := record[tokens[1]]; present {
				followPointer(child, tokens[2:], with(location, tokens[1]), key, found)
			}
		}
	case "items":
		if list, ok := asList(node); ok {
			for i, item := range list {
				followPointer(item, tokens[1:], with(location, strconv.Itoa(i)), key, found)
			}
		}
	case "additionalProperties":
		if record, ok := asObject(node); ok {
			for name, child := range record {
				followPointer(child, tokens[1:], with(location, name), key, found)
			}
		}
	case "anyOf", "oneOf", "allOf":
		if len(tokens) > 1 {
			followPointer(node, tokens[2:], location, key, found)
		}
	}
}

func compareLocations(a, b []string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if c := compareSegments(a[i], b[i]); c != 0 {
			return c
		}
	}
	return len(a) - len(b)
}

// compareSegments orders two segments of a location: an index, a run of digits, by its number, which
// is its length and then its text, so that no number is parsed and none is too long to compare; an
// index before a key of text; and two keys by their text. It is one order over any segments, so that
// the first of several places is the same whichever is met first.
func compareSegments(a, b string) int {
	digitsA, digitsB := isDigits(a), isDigits(b)
	switch {
	case digitsA && digitsB && len(a) != len(b):
		return cmp.Compare(len(a), len(b))
	case digitsA != digitsB && digitsA:
		return -1
	case digitsA != digitsB:
		return 1
	}
	return strings.Compare(a, b)
}

// isDigits says whether a segment is a run of ASCII digits, as an index is written.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Check makes the checks of the release's family that a schema cannot hold, which the contracts
// page lists, on a document the schema accepted: what no single field says, and the rules of
// the provider's record. It answers a *ValidationError with the place and the check's words, the
// first by the order of the checks and then by location, so that the same document is always
// refused for the same reason.
func (c *Contracts) Check(version, view string, doc any) error {
	r, _, err := c.schemaOf(version, view)
	if err != nil {
		return err
	}
	check, known := families[r.family]
	if !known {
		return fmt.Errorf("contracts: quorum %s is of the family %q, whose results no adapter reads", version, r.family)
	}
	return check(r, view, doc)
}

// families are the cross-checks of each family of releases the platform reads. New refuses a manifest
// that lists a release of another, so that no upload of such a release meets a family with no checks.
var families = map[string]func(r *release, view string, doc any) error{"v1": checkV1}
