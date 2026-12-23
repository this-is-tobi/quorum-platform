package triage

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The organization's expiries are held to these bounds in days, which the table's checks hold as well. An organization that
// never saved them has the default, which is what a not exploitable judgement always held for.
const (
	DefaultExpiryDays = 180
	MinExpiryDays     = 1
	MaxExpiryDays     = 3650
)

// Settings is how long a decision holds, in days from the time it is recorded: what an admin sets for the organization.
type Settings struct {
	NotExploitableDays int `json:"notExploitableDays" minimum:"1" maximum:"3650" doc:"How many days a not exploitable judgement holds before it reads as undecided again, 1 to 3,650. 180 until an admin sets it."`
	SuppressionDays    int `json:"suppressionDays" minimum:"1" maximum:"3650" doc:"How many days a suppression holds before the finding is listed again, 1 to 3,650. 180 until an admin sets it."`
}

// SettingsOf is the organization's expiries as the transaction q belongs to reads them: the defaults for an organization
// that never saved any. A decision takes them at the time it is recorded.
func SettingsOf(ctx context.Context, q *db.Queries) (Settings, error) {
	row, err := q.GetOrgSettings(ctx)
	if errors.Is(err, store.ErrNoRows) {
		return Settings{NotExploitableDays: DefaultExpiryDays, SuppressionDays: DefaultExpiryDays}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	return Settings{NotExploitableDays: int(row.NotExploitableDays), SuppressionDays: int(row.SuppressionDays)}, nil
}

func daysInvalid() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "settings.days-invalid", "Each expiry is 1 to 3,650 days.")
}

func inBounds(days int) bool { return days >= MinExpiryDays && days <= MaxExpiryDays }

// The column's integer, of days that are in their bounds already: the clamp changes nothing and shows the conversion cannot overflow.
func columnDays(days int) int32 { return int32(min(max(days, MinExpiryDays), MaxExpiryDays)) }

type settingsOutput struct{ Body Settings }

type putSettingsInput struct {
	Body Settings
}

// registerSettings adds the routes of the organization's expiries. Reading them needs findings.read, which every role holds:
// the dialogs that record a not exploitable judgement or a suppression say how long it holds, and they are a triager's.
// Setting them needs settings.write, an admin's.
func registerSettings(a huma.API, reg *routes.Registry, s *store.Store, failure *huma.Response, clock func() time.Time) {
	api.RegisterHeld(a, reg, huma.Operation{
		OperationID: "get-triage-settings",
		Method:      http.MethodGet,
		Path:        "/v1/settings/triage",
		Summary:     "How long a decision holds",
		Description: "The organization's expiries: the days a not exploitable judgement holds and the days a suppression holds, each from the time " +
			"it is recorded. 180 each until an admin sets them. Every role that reads findings reads them, since the dialogs that record a " +
			"judgement or a suppression say how long it holds.",
		Tags:      []string{"settings"},
		Responses: map[string]*huma.Response{"default": failure},
	}, authz.FindingsRead, func(ctx context.Context, _ *struct{}) (*settingsOutput, error) {
		var held Settings
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			var err error
			held, err = SettingsOf(ctx, q)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &settingsOutput{Body: held}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "put-triage-settings",
		Method:      http.MethodPut,
		Path:        "/v1/settings/triage",
		Summary:     "Set how long a decision holds",
		Description: "Both expiries, each 1 to 3,650 days (else 422 settings.days-invalid), which replace the organization's. A decision takes " +
			"the days at the time it is recorded: one made before keeps the time it expires at.",
		Tags: []string{"settings"},
		// The bounds are the platform's and answer in their own words, as settings.days-invalid: Huma's check of the body would answer
		// the same refusals in its own, so the body's schema documents them and the code holds them.
		SkipValidateBody: true,
		Responses:        map[string]*huma.Response{"default": failure},
	}, authz.SettingsWrite, func(ctx context.Context, in *putSettingsInput) (*settingsOutput, error) {
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		if !inBounds(in.Body.NotExploitableDays) || !inBounds(in.Body.SuppressionDays) {
			return nil, daysInvalid()
		}
		var saved Settings
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			held, err := q.HoldOrgSettings(ctx, db.HoldOrgSettingsParams{
				NotExploitableDays: DefaultExpiryDays, SuppressionDays: DefaultExpiryDays, UpdatedBy: &person.ID,
			})
			if err != nil {
				return err
			}
			row, err := q.UpsertOrgSettings(ctx, db.UpsertOrgSettingsParams{
				NotExploitableDays: columnDays(in.Body.NotExploitableDays), SuppressionDays: columnDays(in.Body.SuppressionDays), UpdatedBy: &person.ID,
			})
			if err != nil {
				return err
			}
			saved = Settings{NotExploitableDays: int(row.NotExploitableDays), SuppressionDays: int(row.SuppressionDays)}
			before := Settings{NotExploitableDays: int(held.NotExploitableDays), SuppressionDays: int(held.SuppressionDays)}
			return recordChange(ctx, q, person, s.Org(), before, saved, clock())
		})
		if err != nil {
			return nil, err
		}
		return &settingsOutput{Body: saved}, nil
	})
}

// recordChange writes to the audit trail what each expiry that changed was and is now, and nothing when neither did.
func recordChange(ctx context.Context, q *db.Queries, person authn.Principal, org uuid.UUID, before, after Settings, at time.Time) error {
	detail := map[string]any{}
	if before.NotExploitableDays != after.NotExploitableDays {
		detail["notExploitableDaysFrom"], detail["notExploitableDaysTo"] = before.NotExploitableDays, after.NotExploitableDays
	}
	if before.SuppressionDays != after.SuppressionDays {
		detail["suppressionDaysFrom"], detail["suppressionDaysTo"] = before.SuppressionDays, after.SuppressionDays
	}
	if len(detail) == 0 {
		return nil
	}
	return audit.Append(ctx, q, at, audit.Entry{
		Actor: person.Actor(), Action: audit.TriageSettingsChanged, ObjectType: audit.ObjectOrganization, ObjectID: org.String(), Detail: detail,
	})
}
