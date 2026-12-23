// Package teams is the roles below the organization's: the teams an admin of the organization makes and fills, and who
// holds which role on one project, a person of their own or a team for its people.
//
// The roles themselves, how the highest of a person's is read, and what each lets them do, are authz's.
package teams

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// noRole is how a person or a team that holds none on a project is written, in the list and in the request that takes a
// role away, as the organization's members are.
const noRole = "none"

// TeamSummary is a team as the list shows it.
type TeamSummary struct {
	Slug     string `json:"slug" doc:"The name its routes and its page call it by."`
	Name     string `json:"name" doc:"The name people read."`
	People   int    `json:"people" doc:"How many people are in it."`
	Projects int    `json:"projects" doc:"On how many projects it gives them a role, the archived ones included."`
}

// Team is a team with who is in it and the roles it gives them.
type Team struct {
	Slug     string        `json:"slug" doc:"The name its routes and its page call it by."`
	Name     string        `json:"name" doc:"The name people read."`
	Members  []TeamMember  `json:"members" nullable:"false" doc:"The people in it, by name."`
	Projects []TeamProject `json:"projects" nullable:"false" doc:"The projects it gives them a role on, by name, the archived ones included."`
}

// TeamMember is a person in a team.
type TeamMember struct {
	ID         uuid.UUID `json:"id" format:"uuid" doc:"The person's id in the platform."`
	Name       string    `json:"name" doc:"The person's name, as the identity provider gave it at their last sign-in."`
	IssuerHost string    `json:"issuerHost" doc:"The host of the issuer they signed in through, which names it; empty for the local sign-in."`
	Subject    string    `json:"subject" doc:"The person's subject at the issuer: with the issuer, what identifies them."`
}

// TeamProject is a project a team gives its people a role on.
type TeamProject struct {
	Slug     string `json:"slug" doc:"The project's slug."`
	Name     string `json:"name" doc:"The project's name."`
	Role     string `json:"role" enum:"viewer,triager,admin" doc:"The role the team gives its people there."`
	Archived bool   `json:"archived" doc:"Whether the project is archived: its roles stay and none changes."`
}

func teamNotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "team.not-found", "No such team.")
}

func slugTaken() *problem.Problem {
	return problem.New(http.StatusConflict, "team.slug-taken", "A team has this slug already.")
}

func memberNotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "member.not-found", "No such member.")
}

// issuerHost is the host that names an issuer to a person, empty for the local sign-in.
func issuerHost(issuer string) string { return config.OIDC{Issuer: issuer}.IssuerHost() }

// teamOf reads a team, in the transaction q belongs to.
func teamOf(ctx context.Context, q *db.Queries, slug string) (db.TeamBySlugRow, error) {
	row, err := q.TeamBySlug(ctx, slug)
	if errors.Is(err, store.ErrNoRows) {
		return row, teamNotFound()
	}
	return row, err
}

func summaryOf(row db.TeamBySlugRow) TeamSummary {
	return TeamSummary{Slug: row.Slug, Name: row.Name, People: int(row.People), Projects: int(row.Projects)}
}

// lockTeam is the id of the team a change names, its row held until the transaction ends. A change that also names a
// project locks the project first, so that no two changes wait for each other.
func lockTeam(ctx context.Context, q *db.Queries, slug string) (uuid.UUID, error) {
	id, err := q.LockTeam(ctx, slug)
	if errors.Is(err, store.ErrNoRows) {
		return uuid.Nil, teamNotFound()
	}
	return id, err
}

// teamAct is the entry of the audit trail for an act on a team, which names it by the slug it has too: a team that is deleted
// later has no other.
func teamAct(actor authn.Principal, action audit.Action, id uuid.UUID, slug string) audit.Entry {
	return audit.Entry{
		Actor: actor.Actor(), Action: action, ObjectType: audit.ObjectTeam, ObjectID: id.String(), Detail: map[string]any{"team": slug},
	}
}

// requirePerson refuses an id that is no person's of the organization.
func requirePerson(ctx context.Context, q *db.Queries, id uuid.UUID) error {
	there, err := q.PrincipalExists(ctx, id)
	if err == nil && !there {
		return memberNotFound()
	}
	return err
}
