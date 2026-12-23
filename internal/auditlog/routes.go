// Package auditlog is the audit trail as an admin reads it: its entries, newest first, with the names that what they hold the ids
// of have now, and what the last check of the chain found. Writing the trail and checking it are internal/audit's, which knows no
// route: every package that records an act imports it.
package auditlog

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// pageSize is how many entries a page holds.
const pageSize = 50

// Action is what an entry says was done, which the document lists.
type Action string

// Schema lists the actions the trail records.
func (Action) Schema(huma.Registry) *huma.Schema {
	schema := &huma.Schema{Type: huma.TypeString}
	for _, action := range slices.Sorted(maps.Keys(audit.Details)) {
		schema.Enum = append(schema.Enum, string(action))
	}
	return schema
}

// AuditSubject is who or what an entry names.
type AuditSubject struct {
	Type string `json:"type" doc:"What it is. Who acted is a person, a ci job, a rule or the platform. What was acted on is a person, a team, a project, a trust-binding, a device-sign-in, the organization, a run or a finding."`
	ID   string `json:"id,omitempty" doc:"Its id, and for a run or a finding its number in the project. A ci job has its trust binding's. Absent for a rule and the platform."`
	Name string `json:"name,omitempty" doc:"The name it has now, and for a ci job the name its trust binding had. Absent when the platform holds none: the entry names what was there, which may be gone."`
	// IssuerHost tells two people of one name apart.
	IssuerHost string `json:"issuerHost,omitempty" doc:"For a person, the host of the issuer they signed in through. Absent for the local sign-in."`
}

// AuditProject is the project an entry is about.
type AuditProject struct {
	ID   uuid.UUID `json:"id" doc:"The project's id."`
	Slug string    `json:"slug,omitempty" doc:"The project's slug."`
	Name string    `json:"name,omitempty" doc:"The name the project has now."`
}

// AuditEntry is one entry of the trail.
type AuditEntry struct {
	Seq     int64          `json:"seq" doc:"The entry's number, from 1 with no gap."`
	At      time.Time      `json:"at" doc:"When it was recorded."`
	Actor   AuditSubject   `json:"actor" doc:"Who acted."`
	Action  Action         `json:"action" doc:"What was done."`
	Object  AuditSubject   `json:"object" doc:"What it was done to."`
	Person  *AuditSubject  `json:"person,omitempty" doc:"The person the detail names beside the object, as the one put in a team."`
	Project *AuditProject  `json:"project,omitempty" doc:"The project it was done on. Absent for an act of the organization."`
	Detail  map[string]any `json:"detail" doc:"The keys of the action, each a text, a whole number or a yes or no."`
	Hash    string         `json:"hash" doc:"The entry's hash, in hexadecimal digits."`
}

// AuditPage is a page of the trail, newest first.
type AuditPage struct {
	Entries []AuditEntry `json:"entries" nullable:"false" doc:"The entries, newest first."`
	Next    string       `json:"next,omitempty" doc:"The cursor that reads the next page. Absent on the last."`
	// Check is on every page, so that who reads an entry reads whether the chain holds.
	Check *audit.ChainCheck `json:"check,omitempty" doc:"What the last check of the chain found. Absent before the first."`
}

type listInput struct {
	Cursor  string   `query:"cursor" maxLength:"64" doc:"The next of a page before, as that page gave it."`
	Action  []string `query:"action" maxItems:"32" nullable:"false" doc:"The actions to list, separated by commas: each an action, such as member.role-changed, or what comes before its dot for every action of its kind, such as team. Default: all."`
	Project string   `query:"project" pattern:"^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$" doc:"A project's slug. One that no project holds lists nothing."`
	Person  string   `query:"person" format:"uuid" doc:"A person's id: what they did, and what was done to them."`
}

type listOutput struct{ Body AuditPage }

// Register adds GET /v1/audit, which needs audit.read: an admin's of the organization.
func Register(a huma.API, reg *routes.Registry, s *store.Store) {
	api.Register(a, reg, huma.Operation{
		OperationID: "list-audit-entries",
		Method:      http.MethodGet,
		Path:        "/v1/audit",
		Summary:     "The audit trail, newest first",
		Description: "Who did what, on what and when, 50 entries a page, with what the last check of the chain found. An entry holds ids, " +
			"and the names are the ones those ids have now.",
		Tags: []string{"admin"},
	}, authz.AuditRead, func(ctx context.Context, in *listInput) (*listOutput, error) {
		ask, err := in.query()
		if err != nil {
			return nil, err
		}
		page := AuditPage{Entries: []AuditEntry{}}
		err = s.WithOrgSnapshot(ctx, func(q *db.Queries) error {
			rows, err := q.ListAuditEntries(ctx, ask)
			if err != nil {
				return err
			}
			if len(rows) > pageSize {
				rows = rows[:pageSize]
				page.Next = cursorOf(rows[pageSize-1].Seq)
			}
			for _, row := range rows {
				page.Entries = append(page.Entries, entryOf(row))
			}
			page.Check, err = audit.LastCheck(ctx, q)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &listOutput{Body: page}, nil
	})
}

// query is what the request asks of the trail: one entry more than a page, which says whether another follows.
func (in listInput) query() (ask db.ListAuditEntriesParams, err error) {
	ask.Page = pageSize + 1
	if ask.Before, err = parseCursor(in.Cursor); err != nil {
		return ask, err
	}
	for _, name := range in.Action {
		actions := actionsOf(name)
		if len(actions) == 0 {
			return ask, invalid("action: it names none the trail records, nor a kind of them")
		}
		ask.Actions = append(ask.Actions, actions...)
	}
	if in.Project != "" {
		ask.Project = &in.Project
	}
	if in.Person != "" {
		person, err := uuid.Parse(in.Person)
		if err != nil {
			return ask, invalid("person: it is no id")
		}
		ask.Person = &person
	}
	return ask, nil
}

// actionsOf is the action of that name, or every one of that kind: what comes before the dot.
func actionsOf(name string) (actions []string) {
	for action := range audit.Details {
		if kind, _, _ := strings.Cut(string(action), "."); name == kind || name == string(action) {
			actions = append(actions, string(action))
		}
	}
	return actions
}

// entryOf is a row as the page shows it. An entry that was altered into something that is no detail has none here: the check of
// the chain names it, and the page of the others is not lost with it.
func entryOf(row db.ListAuditEntriesRow) AuditEntry {
	detail, err := audit.ReadDetail(row.Detail)
	if err != nil || detail == nil {
		detail = map[string]any{}
	}
	entry := AuditEntry{
		Seq: row.Seq, At: row.At.UTC(), Action: Action(row.Action), Detail: detail, Hash: hex.EncodeToString(row.Hash),
		Actor:  AuditSubject{Type: row.ActorType, Name: row.ActorName, IssuerHost: hostOf(row.ActorIssuer)},
		Object: AuditSubject{Type: row.ObjectType, ID: row.ObjectID, Name: row.ObjectName, IssuerHost: hostOf(row.ObjectIssuer)},
	}
	if row.ActorID != nil {
		entry.Actor.ID = row.ActorID.String()
	}
	if row.ActorType == audit.CI {
		entry.Actor.Name, _ = detail["binding"].(string)
	}
	if row.PersonID != nil {
		entry.Person = &AuditSubject{Type: audit.Person, ID: row.PersonID.String(), Name: row.PersonName, IssuerHost: hostOf(row.PersonIssuer)}
	}
	if row.ProjectID != nil {
		entry.Project = &AuditProject{ID: *row.ProjectID, Slug: row.ProjectSlug, Name: row.ProjectName}
	}
	return entry
}

func hostOf(issuer string) string { return config.OIDC{Issuer: issuer}.IssuerHost() }

// cursorOf is the place after which a page begins: the number of the last entry of the page before.
func cursorOf(seq int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(seq, 10)))
}

// parseCursor reads a cursor a page gave, and refuses anything else.
func parseCursor(text string) (*int64, error) {
	if text == "" {
		return nil, nil
	}
	refused := invalid("cursor: it is not one this platform gave")
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return nil, refused
	}
	seq, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || seq < 1 || cursorOf(seq) != text {
		return nil, refused
	}
	return &seq, nil
}

func invalid(what string) *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: "+what+".")
}
