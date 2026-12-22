package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

// QuorumRange is the quorum releases the platform holds, from the first to the last.
// It is empty when the platform holds none.
type QuorumRange struct {
	First string `json:"first" doc:"The oldest quorum release this platform reads."`
	Last  string `json:"last" doc:"The newest quorum release this platform holds. It reads the later patches of it too."`
}

// Role is a role of the platform and the permissions it holds, as the server checks them. Fields are only
// added to it: a label, a scope.
type Role struct {
	Name        string   `json:"name" doc:"The role's name."`
	Permissions []string `json:"permissions" nullable:"false" doc:"What the role may do, each as the server checks it."`
}

// Config is what the app needs to know before anyone signs in, from the same
// origin as the app: there is no config.js, and nothing in it is secret.
type Config struct {
	Version       string      `json:"version" doc:"The platform's version."`
	Mode          string      `json:"mode" enum:"oidc,local" doc:"How people sign in: through an OIDC provider, or with a one-time code on one machine."`
	IssuerHost    string      `json:"issuerHost,omitempty" doc:"The OIDC provider's host, in the OIDC mode."`
	Quorum        QuorumRange `json:"quorum" doc:"The quorum releases this platform reads."`
	CSPReportOnly bool        `json:"cspReportOnly" doc:"Whether the content security policy is reported and not enforced."`
	Roles         []Role      `json:"roles" nullable:"false" doc:"Each role and the permissions it holds, as the server checks them, the lowest role first."`
}

type configOutput struct{ Body Config }

// RegisterConfig adds GET /v1/config, public: the sign-in page reads it to know
// which button to draw, the upload page which releases of quorum are read, and the pages which roles hold what
// a person cannot do. The server gives the roles: this package never reads the table of roles.
func RegisterConfig(a huma.API, reg *routes.Registry, cfg config.Config, version string, quorum QuorumRange, roles []Role) {
	Register(a, reg, huma.Operation{
		OperationID: "get-config",
		Method:      http.MethodGet,
		Path:        "/v1/config",
		Summary:     "What the app needs before anyone signs in",
		Tags:        []string{"app"},
	}, routes.Public, func(context.Context, *struct{}) (*configOutput, error) {
		body := Config{Version: version, Mode: "local", Quorum: quorum, CSPReportOnly: cfg.CSPReportOnly, Roles: roles}
		if body.Roles == nil {
			body.Roles = []Role{}
		}
		if cfg.OIDC != nil {
			body.Mode = "oidc"
			body.IssuerHost = cfg.OIDC.IssuerHost()
		}
		return &configOutput{Body: body}, nil
	})
}
