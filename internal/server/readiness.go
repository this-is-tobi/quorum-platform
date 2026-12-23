package server

import (
	"maps"
	"slices"
	"strings"
	"sync"
)

const (
	// SourceDatabase is the source that tells Readiness whether the database is fit to
	// serve. Each thing that can make the platform unfit has a source of its own, so
	// that one recovering never clears another's reason.
	SourceDatabase = "database"
	// SourceOIDC is the source that tells Readiness whether the identity provider has
	// answered, in the OIDC mode.
	SourceOIDC = "oidc"
	// SourceStart is the source that tells Readiness the platform is not serving yet,
	// when its probes answer before its app does: while it waits for its database.
	SourceStart = "start"
)

// sourceOrder is the order /readyz names the platform's own sources in; any other
// source follows them, in alphabetical order.
var sourceOrder = []string{SourceDatabase, SourceOIDC, SourceStart}

// Readiness is what /readyz answers. The zero value is ready. Whatever can make
// the platform unfit to serve, the database, the schema, the identity provider,
// reports it with Set under its own source; the platform is ready only while every
// source is, and the shutdown overrides all of them: nothing brings readiness back
// once it has begun.
type Readiness struct {
	mu sync.Mutex
	// notReady is the reason of each source that is not ready, by source.
	notReady map[string]string
	draining bool
}

// Set says whether source is fit to serve and, when it is not, why, in the words
// /readyz shows after "not ready: ". It changes that source's answer alone.
func (r *Readiness) Set(source string, ready bool, reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ready {
		delete(r.notReady, source)
		return
	}
	if r.notReady == nil {
		r.notReady = map[string]string{}
	}
	r.notReady[source] = reason
}

func (r *Readiness) beginShutdown() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.draining = true
}

// status is the answer /readyz gives. While several sources are not ready it names
// each, joined by "; ", in a fixed order: the platform's own sources first, then the
// others alphabetically. One reason never hides another, and the answer does not
// change between two looks at the same state.
func (r *Readiness) status() (ready bool, reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.draining {
		return false, "shutting down"
	}
	if len(r.notReady) == 0 {
		return true, ""
	}
	sources := slices.Sorted(maps.Keys(r.notReady))
	slices.SortStableFunc(sources, func(a, b string) int { return rank(a) - rank(b) })
	reasons := make([]string, 0, len(sources))
	for _, source := range sources {
		if reason := r.notReady[source]; reason != "" {
			reasons = append(reasons, reason)
		}
	}
	return false, strings.Join(reasons, "; ")
}

// rank is a source's place in sourceOrder, every other source after them.
func rank(source string) int {
	if i := slices.Index(sourceOrder, source); i >= 0 {
		return i
	}
	return len(sourceOrder)
}
