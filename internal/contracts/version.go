package contracts

import (
	"regexp"
	"slices"
	"strings"
)

// maxVersion is the most characters a version may have to be read as one: a release of quorum is
// a few characters, and a version a result names is echoed in a refusal, so one that is a string
// of any length is not one.
const maxVersion = 64

// semver is semver.org's own expression for a semantic version, as the specification gives it.
var semver = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)` +
	`(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?` +
	`(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`)

// version is a semantic version split into its parts. The numbers stay text, since a number
// of any length is a valid one and no integer holds it: with no leading zero, a longer one is the
// greater, and equal lengths compare as text.
type version struct {
	major, minor, patch string
	// extra says the version has a pre-release or a build part.
	extra bool
}

func parse(s string) (version, bool) {
	if len(s) > maxVersion {
		return version{}, false
	}
	m := semver.FindStringSubmatch(s)
	if m == nil {
		return version{}, false
	}
	return version{major: m[1], minor: m[2], patch: m[3], extra: m[4] != "" || m[5] != ""}, true
}

// IsVersion says whether s is a semantic version, with a pre-release or a build part or not.
func IsVersion(s string) bool {
	_, ok := parse(s)
	return ok
}

func compareNumbers(a, b string) int {
	switch {
	case len(a) != len(b):
		if len(a) < len(b) {
			return -1
		}
		return 1
	default:
		return strings.Compare(a, b)
	}
}

func (v version) compare(w version) int {
	for _, pair := range [][2]string{{v.major, w.major}, {v.minor, w.minor}, {v.patch, w.patch}} {
		if c := compareNumbers(pair[0], pair[1]); c != 0 {
			return c
		}
	}
	return 0
}

// Compare orders two versions by the numbers of their core: -1, 0 or 1. A pre-release or a build
// part is not looked at, since the platform holds none and reads none. A string that is no
// version sorts before one that is.
func Compare(a, b string) int {
	va, okA := parse(a)
	vb, okB := parse(b)
	switch {
	case !okA && !okB:
		return strings.Compare(a, b)
	case !okA:
		return -1
	case !okB:
		return 1
	}
	return va.compare(vb)
}

// Released says whether s is a release's version: a semantic one with no pre-release and no build part.
// A platform holds releases alone, so a result of any other version is stored and never read, whatever the
// platform is updated to.
func Released(s string) bool {
	v, ok := parse(s)
	return ok && !v.extra
}

// Kind says how a version stands to the releases the platform holds.
type Kind int

const (
	// Unknown is a version the platform cannot place: one between two it holds that it does not
	// read, one with a pre-release or a build part, whatever it sorts against, which a manifest never
	// lists, and one that is no semantic version.
	Unknown Kind = iota
	// Held is a release the platform reads: one the manifest lists, or a later patch of one.
	Held
	// Older is a release before the first the platform holds.
	Older
	// Newer is a release after the last the platform holds, of a later minor or major.
	Newer
)

func (k Kind) String() string {
	switch k {
	case Held:
		return "held"
	case Older:
		return "older"
	case Newer:
		return "newer"
	default:
		return "unknown"
	}
}

// Class is what the platform makes of a version: whether it reads it, and with which family of
// adapters if it does.
type Class struct {
	Kind Kind
	// Family is the family of the release, for a version that is Held.
	Family string
}

// releaseFor is the release held whose files read the results of version: the release itself, or the
// last patch held before it of the same major and minor. Quorum promises that a patch release changes
// neither the schemas of a result, which a test of its suite holds it to, nor the checks its code makes,
// so the files of an earlier patch read a later one's results. There is none for a version with a
// pre-release or a build part, for one whose minor is not held, and for a patch before the first held of
// its minor.
func (c *Contracts) releaseFor(version string) (*release, bool) {
	v, ok := parse(version)
	if !ok || v.extra || c == nil {
		return nil, false
	}
	for _, r := range slices.Backward(c.releases) {
		held, _ := parse(r.version)
		if held.major == v.major && held.minor == v.minor && held.compare(v) <= 0 {
			return r, true
		}
	}
	return nil, false
}

// Classify says how version stands to the releases held. A version with a pre-release or a build
// part is Unknown whatever it sorts against, never taken for older or newer: it is stored, and no
// update reads it (Released). One that is no semantic version is Unknown too, and an upload refuses it.
func (c *Contracts) Classify(version string) Class {
	v, ok := parse(version)
	if !ok || v.extra || c == nil || len(c.releases) == 0 {
		return Class{Kind: Unknown}
	}
	if r, found := c.releaseFor(version); found {
		return Class{Kind: Held, Family: r.family}
	}
	first, _ := parse(c.releases[0].version)
	last, _ := parse(c.releases[len(c.releases)-1].version)
	switch {
	case v.compare(first) < 0:
		return Class{Kind: Older}
	case v.compare(last) > 0:
		return Class{Kind: Newer}
	}
	return Class{Kind: Unknown}
}

// Newer says whether a stored release is newer than the newest the platform holds: the one place that
// decides so, which a run's page and the attention list both read. A version the platform cannot place,
// one with a pre-release or a build part, or none at all, is not newer: it is unknown. Released says of a
// pre-release or a build that it is never read.
func (c *Contracts) Newer(version string) bool { return c.Classify(version).Kind == Newer }
