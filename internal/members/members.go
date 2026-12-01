// Package members is who holds which role in the organization: the admin's list of the
// people who signed in and the one operation that gives, changes or takes away a role,
// and the first admin the deployment names.
//
// The roles themselves, and what each lets a person do, are authz's.
package members

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// noRole is how a person who holds none is written, in the list and in the request that
// takes a role away.
const noRole = "none"

// Member is a person who signed in, and the role the organization gave them.
type Member struct {
	ID         uuid.UUID `json:"id" format:"uuid" doc:"The person's id in the platform, which names them in the request that sets their role."`
	Name       string    `json:"name" doc:"The person's name, as the identity provider gave it at their last sign-in."`
	IssuerHost string    `json:"issuerHost" doc:"The host of the issuer they signed in through, which names it; empty for the local sign-in."`
	Subject    string    `json:"subject" doc:"The person's subject at the issuer: with the issuer, what identifies them."`
	Role       string    `json:"role" enum:"viewer,triager,admin,none" doc:"The role they hold in the organization, none while they hold none."`
	LastSeenAt time.Time `json:"lastSeenAt" doc:"When the person last used the platform."`
}

// memberOf is a member as the API writes them. The list's rows and a single member's hold
// the same columns, so the list converts each to the other's type.
func memberOf(r db.GetMemberRow) Member {
	role := r.Role
	if role == "" {
		role = noRole
	}
	return Member{
		ID: r.ID, Name: r.Name, IssuerHost: config.OIDC{Issuer: r.Issuer}.IssuerHost(), Subject: r.Subject,
		Role: role, LastSeenAt: r.LastSeenAt,
	}
}

type listOutput struct {
	Body []Member `nullable:"false"`
}

type setRoleInput struct {
	Principal string `path:"principal" format:"uuid" doc:"The id of the person, as the list names it."`
	Body      struct {
		Role string `json:"role" enum:"viewer,triager,admin,none" doc:"The role to give them, or none to take theirs away."`
	}
}

type setOutput struct{ Body Member }

func notFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "member.not-found", "No such member.")
}

func lastAdmin() *problem.Problem {
	return problem.New(http.StatusConflict, "member.last-admin", "The organization keeps at least one admin.")
}

// Register adds the admin's two routes: the list of members, which needs members.read,
// and the setting of one's role, which needs members.write.
func Register(a huma.API, reg *routes.Registry, s *store.Store) {
	api.Register(a, reg, huma.Operation{
		OperationID: "list-members",
		Method:      http.MethodGet,
		Path:        "/v1/admin/members",
		Summary:     "The people who signed in, and the role each holds",
		Tags:        []string{"admin"},
	}, authz.MembersRead, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		var rows []db.ListMembersRow
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			var err error
			rows, err = q.ListMembers(ctx)
			return err
		})
		if err != nil {
			return nil, err
		}
		listed := make([]Member, len(rows))
		for i, row := range rows {
			listed[i] = memberOf(db.GetMemberRow(row))
		}
		return &listOutput{Body: listed}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "set-member-role",
		Method:      http.MethodPut,
		Path:        "/v1/admin/members/{principal}",
		Summary:     "Give a person a role, change it or take it away",
		Description: "The organization keeps at least one admin: lowering or removing the last one is refused.",
		Tags:        []string{"admin"},
	}, authz.MembersWrite, func(ctx context.Context, in *setRoleInput) (*setOutput, error) {
		actor, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		target, err := uuid.Parse(in.Principal)
		if err != nil {
			return nil, err
		}
		var changed Member
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			var err error
			changed, err = setRole(ctx, q, actor, target, in.Body.Role)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &setOutput{Body: changed}, nil
	})
}

// setRole gives target the role, in the transaction q belongs to. It takes the lock on the
// organization's admins first, so that two requests lowering the last two admins at once
// are decided one after the other: the second finds the first's change, and is refused.
func setRole(ctx context.Context, q *db.Queries, actor authn.Principal, target uuid.UUID, role string) (Member, error) {
	admins, err := q.LockOrganizationAdmins(ctx)
	if err != nil {
		return Member{}, err
	}
	current, err := q.GetMember(ctx, target)
	if errors.Is(err, store.ErrNoRows) {
		return Member{}, notFound()
	}
	if err != nil {
		return Member{}, err
	}
	if current.Role == string(authz.Admin) && role != string(authz.Admin) && !hasAnotherThan(admins, target) {
		return Member{}, lastAdmin()
	}
	if role == noRole {
		err = q.DeleteOrganizationRole(ctx, target)
	} else {
		err = q.SetOrganizationRole(ctx, db.SetOrganizationRoleParams{SubjectID: target, Relation: role, CreatedBy: &actor.ID})
	}
	if err != nil {
		return Member{}, err
	}
	changed, err := q.GetMember(ctx, target)
	if err != nil {
		return Member{}, err
	}
	return memberOf(changed), nil
}

func hasAnotherThan(admins []uuid.UUID, id uuid.UUID) bool {
	for _, admin := range admins {
		if admin != id {
			return true
		}
	}
	return false
}

// Bootstrap makes the person who just signed in the organization's first admin when they
// are the one the deployment names, and the organization has no admin. subject is what
// QUORUM_PLATFORM_BOOTSTRAP_ADMIN holds: the issuer is the configured one's, which the
// caller checks, since only its sign-ins reach here. It runs in the transaction that
// writes the person and begins their session, and does nothing for anyone else or once
// an admin exists, itself included: a variable left set does not bring an admin back.
func Bootstrap(ctx context.Context, q *db.Queries, p authn.Principal, subject string, log *slog.Logger) error {
	if subject == "" || p.Subject != subject {
		return nil
	}
	written, err := q.WriteFirstAdmin(ctx, p.ID)
	if err != nil {
		return err
	}
	if written > 0 {
		log.Info("the first admin is " + p.Subject + ", from QUORUM_PLATFORM_BOOTSTRAP_ADMIN")
	}
	return nil
}
