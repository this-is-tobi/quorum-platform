package triage_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

const settingsPath = "/v1/settings/triage"

// settings is what the API answers the organization's expiries with, read strictly: a field the document does not
// name is a field it does not promise.
type settings struct {
	NotExploitableDays int `json:"notExploitableDays"`
	SuppressionDays    int `json:"suppressionDays"`
}

// setSettings sends the expiries as the person of the cookie does.
func (e *env) setSettings(cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do(http.MethodPut, settingsPath, cookie, body)
}

func TestTheSettingsDefaultTo180Days(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	days := settings{NotExploitableDays: 180, SuppressionDays: 180}

	rec := e.Do(http.MethodGet, settingsPath, e.admin, "")

	if rec.Code != http.StatusOK {
		t.Fatalf("the settings answered %d %q, want 200", rec.Code, rec.Body)
	}
	if got := decoded[settings](t, rec); got != days {
		t.Errorf("an organization that set nothing has %+v, want 180 days each", got)
	}
	var held int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*) from org_settings") })
	if held != 0 {
		t.Errorf("reading the defaults wrote %d rows, want none", held)
	}

	var read triage.Settings
	err := e.Store.WithOrgRead(t.Context(), func(q *db.Queries) error {
		var err error
		read, err = triage.SettingsOf(t.Context(), q)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if read != (triage.Settings{NotExploitableDays: 180, SuppressionDays: 180}) {
		t.Errorf("SettingsOf with no row is %+v, want 180 days each", read)
	}

	// The table's own defaults are the same, so that a row made of the organization's id alone says what no row does.
	var notExploitable, suppression int
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("insert into org_settings (org_id) select id from organizations")
		o.Scan([]any{&notExploitable, &suppression}, "select not_exploitable_days, suppression_days from org_settings")
	})
	if notExploitable != 180 || suppression != 180 {
		t.Errorf("a row of defaults holds %d and %d days, want 180 each", notExploitable, suppression)
	}
}

func TestAnAdminSetsTheExpiries(t *testing.T) {
	e := newEnv(t, platformtest.Options{})

	rec := e.setSettings(e.admin, `{"notExploitableDays": 90, "suppressionDays": 30}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("the admin's PUT answered %d %q, want 200", rec.Code, rec.Body)
	}
	want := settings{NotExploitableDays: 90, SuppressionDays: 30}
	if got := decoded[settings](t, rec); got != want {
		t.Errorf("the PUT answered %+v, want what it saved, %+v", got, want)
	}
	for name, cookie := range map[string]*http.Cookie{"an admin": e.admin, "a triager": e.triager, "a viewer": e.viewer} {
		if got := decoded[settings](t, e.Do(http.MethodGet, settingsPath, cookie, "")); got != want {
			t.Errorf("%s reads %+v, want %+v", name, got, want)
		}
	}
	var by string
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&by}, "select updated_by::text from org_settings") })
	if by != e.boss.ID.String() {
		t.Errorf("the settings name %s as who set them, want the admin, %s", by, e.boss.ID)
	}

	t.Run("a second PUT replaces the first, and keeps one row", func(t *testing.T) {
		if rec := e.setSettings(e.admin, `{"notExploitableDays": 365, "suppressionDays": 1}`); rec.Code != http.StatusOK {
			t.Fatalf("the second PUT answered %d %q, want 200", rec.Code, rec.Body)
		}
		if got := decoded[settings](t, e.Do(http.MethodGet, settingsPath, e.admin, "")); got != (settings{NotExploitableDays: 365, SuppressionDays: 1}) {
			t.Errorf("the settings read %+v after the second PUT, want 365 and 1", got)
		}
		var rows int
		e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&rows}, "select count(*) from org_settings") })
		if rows != 1 {
			t.Errorf("the organization holds %d rows of settings, want one", rows)
		}
	})
}

func TestATriagerCannotSetThem(t *testing.T) {
	e := newEnv(t, platformtest.Options{})

	for name, cookie := range map[string]*http.Cookie{"a triager": e.triager, "a viewer": e.viewer} {
		rec := e.setSettings(cookie, `{"notExploitableDays": 5, "suppressionDays": 5}`)
		if rec.Code != http.StatusForbidden || platformtest.ProblemOf(t, rec)["code"] != "authz.denied" {
			t.Errorf("%s's PUT answered %d %q, want 403 authz.denied", name, rec.Code, rec.Body)
		}
	}
	if rec := e.setSettings(nil, `{"notExploitableDays": 5, "suppressionDays": 5}`); rec.Code != http.StatusUnauthorized {
		t.Errorf("a PUT with no session answered %d %q, want 401", rec.Code, rec.Body)
	}
	if got := decoded[settings](t, e.Do(http.MethodGet, settingsPath, e.admin, "")); got != (settings{NotExploitableDays: 180, SuppressionDays: 180}) {
		t.Errorf("the refused PUTs left %+v, want the defaults", got)
	}
	var rows int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&rows}, "select count(*) from org_settings") })
	if rows != 0 {
		t.Errorf("the refused PUTs left %d rows, want none", rows)
	}
}

// Every role reads the days its dialogs show (RC8): the suppress and not exploitable dialogs are a triager's.
func TestATriagerReadsTheExpiries(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	if rec := e.setSettings(e.admin, `{"notExploitableDays": 45, "suppressionDays": 60}`); rec.Code != http.StatusOK {
		t.Fatalf("the PUT answered %d %q", rec.Code, rec.Body)
	}

	for name, cookie := range map[string]*http.Cookie{"a triager": e.triager, "a viewer": e.viewer} {
		rec := e.Do(http.MethodGet, settingsPath, cookie, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s's GET answered %d %q, want 200", name, rec.Code, rec.Body)
		}
		if got := decoded[settings](t, rec); got != (settings{NotExploitableDays: 45, SuppressionDays: 60}) {
			t.Errorf("%s reads %+v, want 45 and 60 days", name, got)
		}
	}
	if rec := e.Do(http.MethodGet, settingsPath, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a GET with no session answered %d %q, want 401", rec.Code, rec.Body)
	}
	// A person who holds no role reads nothing of the organization.
	nobody, _ := e.SignIn("nobody", "")
	if rec := e.Do(http.MethodGet, settingsPath, nobody, ""); rec.Code != http.StatusForbidden {
		t.Errorf("a GET by a person with no role answered %d %q, want 403", rec.Code, rec.Body)
	}
}

func TestEachExpiryIsOneTo3650Days(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	const title = "Each expiry is 1 to 3,650 days."

	for _, tc := range []struct {
		name, body string
		refused    bool
	}{
		{"one day each", `{"notExploitableDays": 1, "suppressionDays": 1}`, false},
		{"3,650 days each", `{"notExploitableDays": 3650, "suppressionDays": 3650}`, false},
		{"no day for a not exploitable judgement", `{"notExploitableDays": 0, "suppressionDays": 30}`, true},
		{"no day for a suppression", `{"notExploitableDays": 30, "suppressionDays": 0}`, true},
		{"a negative expiry", `{"notExploitableDays": -1, "suppressionDays": 30}`, true},
		{"a not exploitable judgement of 3,651 days", `{"notExploitableDays": 3651, "suppressionDays": 30}`, true},
		{"a suppression of 3,651 days", `{"notExploitableDays": 30, "suppressionDays": 3651}`, true},
		{"an expiry of a value too large for an int", fmt.Sprintf(`{"notExploitableDays": %d, "suppressionDays": 30}`, int64(1)<<40), true},
		{"a body that names neither", `{}`, true},
		{"a body that names one", `{"notExploitableDays": 30}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := decoded[settings](t, e.Do(http.MethodGet, settingsPath, e.admin, ""))

			rec := e.setSettings(e.admin, tc.body)

			if !tc.refused {
				if rec.Code != http.StatusOK {
					t.Fatalf("answered %d %q, want 200", rec.Code, rec.Body)
				}
				return
			}
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("answered %d %q, want 422", rec.Code, rec.Body)
			}
			if body := platformtest.ProblemOf(t, rec); body["code"] != "settings.days-invalid" || body["title"] != title {
				t.Errorf("problem %v, want settings.days-invalid %q", body, title)
			}
			if after := decoded[settings](t, e.Do(http.MethodGet, settingsPath, e.admin, "")); after != before {
				t.Errorf("a refused PUT left %+v, want %+v as it was", after, before)
			}
		})
	}

	t.Run("a body that is no number is refused as a request", func(t *testing.T) {
		rec := e.setSettings(e.admin, `{"notExploitableDays": "ninety", "suppressionDays": 30}`)

		if rec.Code != http.StatusUnprocessableEntity || platformtest.ProblemOf(t, rec)["code"] != "request.invalid" {
			t.Errorf("answered %d %q, want 422 request.invalid", rec.Code, rec.Body)
		}
	})
}
