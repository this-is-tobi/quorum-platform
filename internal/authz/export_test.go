package authz

import (
	"context"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

// NewOn is a Checker that reads from src, which a test counts the reads of.
func NewOn(src source) *Checker { return &Checker{source: src} }

// Access is the one read Route makes of a request: the object it names and the roles the person
// holds there.
func (c *Checker) Access(ctx context.Context, p authn.Principal, route routes.Route, slug string) (Object, Roles, error) {
	return c.access(ctx, p, route, slug)
}
