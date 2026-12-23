package authn

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

// Me is who is signed in, as the app shows them, and what their role lets them do.
type Me struct {
	Name        string   `json:"name" doc:"The person's name, as the identity provider gives it."`
	IssuerHost  string   `json:"issuerHost" doc:"The host of the issuer the person signed in through, which names it; empty for the local sign-in."`
	Subject     string   `json:"subject" doc:"The person's subject at the issuer: what an admin gives a role to."`
	Mode        string   `json:"mode" enum:"oidc,local" doc:"How the person signed in: through an OIDC provider, or with a one-time code on one machine."`
	Role        string   `json:"role" doc:"The person's role in the organization, empty while they have none."`
	Permissions []string `json:"permissions" nullable:"false" doc:"What the role lets the person do, empty while they have none."`
	Projects    int      `json:"projects" doc:"On how many projects the person holds a role of their own or a team's, the archived ones included: a person with no role in the organization reads those alone."`
	StepUp      StepUp   `json:"stepUp" doc:"How recent the person's sign-in is, which a change of who can do what asks."`
	NoAdmin     bool     `json:"noAdmin" doc:"True for a person with no role anywhere while the organization has no admin who can sign in: the first one is still to be named, as the deployment's bootstrap setting does."`
}

type meOutput struct{ Body Me }

// registerMe adds GET /v1/me, which needs a session. The role and its permissions are
// read through RoleOf, which the server gives; without it they are empty.
func registerMe(a huma.API, reg *routes.Registry, s *Sessions) {
	api.Register(a, reg, huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/v1/me",
		Summary:     "Who is signed in, and what their role lets them do",
		Tags:        []string{"sign-in"},
	}, routes.Session, func(ctx context.Context, _ *struct{}) (*meOutput, error) {
		p, err := Require(ctx)
		if err != nil {
			return nil, err
		}
		me := Me{
			Name: p.Name, IssuerHost: config.OIDC{Issuer: p.Issuer}.IssuerHost(), Subject: p.Subject,
			Mode: s.mode(), Permissions: []string{}, StepUp: s.stepUp(p),
		}
		if s.RoleOf != nil {
			role, permissions, projects, err := s.RoleOf(ctx, p)
			if err != nil {
				return nil, err
			}
			me.Role, me.Projects = role, projects
			if permissions != nil {
				me.Permissions = permissions
			}
		}
		if me.Role == "" && me.Projects == 0 && s.NoAdmin != nil {
			noAdmin, err := s.NoAdmin(ctx)
			if err != nil {
				return nil, err
			}
			me.NoAdmin = noAdmin
		}
		return &meOutput{Body: me}, nil
	})
}
