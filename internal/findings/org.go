package findings

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
)

type orgInput struct {
	Q      string `query:"q" maxLength:"500" doc:"The filter line as the person typed it: the words of a project's queue, and project, which takes a project's slug and lists that project, archived or not. An unknown word is 422 filter.unknown."`
	Sort   Sort   `query:"sort" enum:"level,first-seen,last-seen,file" default:"level" doc:"The order: level (high first, then the most recently seen), first-seen (the oldest first), last-seen (the most recently seen first) or file (by path, then line; across projects, by project first). Each ends in the finding's number."`
	Cursor string `query:"cursor" maxLength:"4096" doc:"The next of a page before, as that page gave it. It holds for the sort that page was read in."`
	Limit  int32  `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"How many findings a page holds."`
}

// registerOrg adds the queue across projects, which needs findings.read of any project and shows those it is held on.
func registerOrg(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.RegisterHeld(a, reg, huma.Operation{
		OperationID: "list-org-findings",
		Method:      http.MethodGet,
		Path:        "/v1/findings",
		Summary:     "The queue across projects: the findings of every active project the person holds a role on, as the filter keeps them",
		Description: "The same queue as a project's, with each row naming its project. Archived projects are left out unless the filter " +
			"names one, project:<slug>; a slug no project holds, or whose project the person holds no role on, lists nothing. Every count is " +
			"of the same projects.",
		Tags: []string{"findings"},
	}, authz.FindingsRead, func(ctx context.Context, in *orgInput) (*queueOutput, error) {
		filter, err := ParseOrgFilter(in.Q)
		if err != nil {
			return nil, err
		}
		after, err := parseCursor(in.Cursor, in.Sort, true)
		if err != nil {
			return nil, err
		}
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		queue, err := queueOf(ctx, s, person, "", filter, in.Sort, after, in.Limit, store.Timestamp(clock()))
		if err != nil {
			return nil, err
		}
		return &queueOutput{Body: queue}, nil
	})
}
