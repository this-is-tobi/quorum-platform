package triage_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
)

// suppressed is a person's suppression of a finding, with the extra fields a test names.
func suppressed(extra ...any) map[string]any {
	body := map[string]any{"axis": "suppression", "value": "suppressed"}
	for i := 0; i+1 < len(extra); i += 2 {
		body[extra[i].(string)] = extra[i+1]
	}
	return body
}

// rowOfTheFixture is the row the fixture's finding cites: the row of its evidence that the evidenceRow names, which is what a
// suppression that holds until its row changes keeps the digest of.
const rowOfTheFixture = "+  return;"

func rowDigest(row string) string {
	sum := sha256.Sum256([]byte(row))
	return hex.EncodeToString(sum[:])
}

// triggerOf is the trigger a decision keeps, as the database holds it: none for a decision that keeps none.
func (e *env) triggerOf(id uuid.UUID) map[string]any {
	e.T.Helper()
	var raw *string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&raw}, "select trigger::text from decisions where id = $1", id)
	})
	if raw == nil {
		return nil
	}
	var trigger map[string]any
	if err := json.Unmarshal([]byte(*raw), &trigger); err != nil {
		e.T.Fatalf("the trigger %q: %v", *raw, err)
	}
	return trigger
}

// suppressionPage is the part of a finding's page that says what holds of its suppression.
type suppressionPage struct {
	Suppression struct {
		Value   string
		Expired *struct{ On time.Time }
	}
	Decisions []decision
}

func (e *env) suppressionOf(finding int) suppressionPage {
	e.T.Helper()
	rec := e.Do(http.MethodGet, fmt.Sprintf("/v1/projects/alpha/findings/%d", finding), e.viewer, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the page of finding %d answered %d %q", finding, rec.Code, rec.Body)
	}
	return decoded[suppressionPage](e.T, rec)
}

// listed is the numbers the project's queue lists for a filter, in its order.
func (e *env) listed(q string) []int {
	e.T.Helper()
	rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings?limit=200&q="+q, e.viewer, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the queue at %q answered %d %q", q, rec.Code, rec.Body)
	}
	var queue struct{ Rows []struct{ Number int } }
	if err := json.Unmarshal(rec.Body.Bytes(), &queue); err != nil {
		e.T.Fatal(err)
	}
	numbers := make([]int, len(queue.Rows))
	for i, row := range queue.Rows {
		numbers[i] = row.Number
	}
	slices.Sort(numbers)
	return numbers
}

func TestASuppressionTakesTheOrganizationsDays(t *testing.T) {
	const day = 24 * time.Hour
	clock := platformtest.NewClockWithNanoseconds()
	e := newEnv(t, platformtest.Options{Clock: clock.Now})
	e.upload(findingsOf(t, 5))
	setDays := func(days int) {
		t.Helper()
		if rec := e.setSettings(e.admin, fmt.Sprintf(`{"notExploitableDays": 11, "suppressionDays": %d}`, days)); rec.Code != http.StatusOK {
			t.Fatalf("setting %d days answered %d %q", days, rec.Code, rec.Body)
		}
	}

	setDays(45)
	made := e.recorded(1, suppressed("recheck", "row", "note", "Waiting for the fix."))

	if want := store.Timestamp(clock.Now()).Add(45 * day); made.ExpiresAt == nil || !made.ExpiresAt.Equal(want) {
		t.Fatalf("with 45 days set, the suppression expires at %v, want 45 days after it was made, %s", made.ExpiresAt, want)
	}
	if made.Axis != "suppression" || made.Value != "suppressed" || made.DeciderType != "person" || made.Recheck != "row" || made.Run != 0 {
		t.Errorf("the suppression answered as %+v, want a person's suppressed, re-checked by its row, naming no run", made)
	}

	t.Run("it keeps the digest of the row it was shown, and what re-checks it", func(t *testing.T) {
		want := map[string]any{"recheck": "row", "row": rowDigest(rowOfTheFixture)}
		if got := e.triggerOf(made.ID); !equal(got, want) {
			t.Errorf("the suppression keeps the trigger %v, want %v", got, want)
		}
	})

	t.Run("the days are those of the time it is recorded", func(t *testing.T) {
		setDays(7)
		clock.Advance(day)
		week := e.recorded(2, suppressed("recheck", "row"))
		if want := store.Timestamp(clock.Now()).Add(7 * day); week.ExpiresAt == nil || !week.ExpiresAt.Equal(want) {
			t.Errorf("with 7 days set, the suppression expires at %v, want 7 days after it was made, %s", week.ExpiresAt, want)
		}
		var kept time.Time
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&kept}, "select expires_at from decisions where id = $1", made.ID)
		})
		if !kept.Equal(*made.ExpiresAt) {
			t.Errorf("the earlier suppression expires at %v now, want %v as it was recorded", kept, made.ExpiresAt)
		}
	})

	t.Run("a re-check of the file keeps no row", func(t *testing.T) {
		got := e.recorded(3, suppressed("recheck", "file"))
		if got.Recheck != "file" || !equal(e.triggerOf(got.ID), map[string]any{"recheck": "file"}) {
			t.Errorf("the suppression is %+v and keeps %v, want a re-check of the file and the trigger {recheck: file}", got, e.triggerOf(got.ID))
		}
	})

	t.Run("the date alone keeps no trigger", func(t *testing.T) {
		got := e.recorded(4, suppressed())
		if got.Recheck != "" || got.ExpiresAt == nil || e.triggerOf(got.ID) != nil {
			t.Errorf("the suppression is %+v and keeps %v, want no re-check, an expiry and no trigger", got, e.triggerOf(got.ID))
		}
	})

	t.Run("lifting one expires nothing and keeps no trigger", func(t *testing.T) {
		lifted := e.recorded(1, map[string]any{"axis": "suppression", "value": "none", "follows": made.ID})
		if lifted.ExpiresAt != nil || lifted.Recheck != "" || lifted.Supersedes == nil || *lifted.Supersedes != made.ID || e.triggerOf(lifted.ID) != nil {
			t.Errorf("the lifting is %+v and keeps %v, want none, following the suppression", lifted, e.triggerOf(lifted.ID))
		}
	})
}

// equal says whether two documents of JSON say the same.
func equal(a, b map[string]any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func TestANeverSuppressionNeedsARecheck(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 3))

	rec := e.decide(e.admin, 1, suppressed("never", true))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("an admin's never with no re-check answered %d %q, want 422", rec.Code, rec.Body)
	}
	if body := platformtest.ProblemOf(t, rec); body["code"] != "decision.never-needs-recheck" ||
		body["title"] != "A suppression that never expires needs a re-check: its row or its file." {
		t.Errorf("problem %v, want decision.never-needs-recheck with its words", body)
	}
	var held int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*) from decisions") })
	if held != 0 {
		t.Errorf("the refused decision left %d rows, want none", held)
	}

	for _, recheck := range []string{"row", "file"} {
		t.Run("with a re-check of the "+recheck+" it has no expiry", func(t *testing.T) {
			finding := map[string]int{"row": 2, "file": 3}[recheck]
			rec := e.decide(e.admin, finding, suppressed("never", true, "recheck", recheck))

			if rec.Code != http.StatusCreated {
				t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
			}
			var raw map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			if _, present := raw["expiresAt"]; present || raw["recheck"] != recheck {
				t.Errorf("the decision is %v, want no expiresAt and the re-check %s", raw, recheck)
			}
			var expires *time.Time
			e.AsOwner(func(o platformtest.Owner) {
				o.Scan([]any{&expires}, "select expires_at from decisions where id = $1", decoded[decision](t, rec).ID)
			})
			if expires != nil {
				t.Errorf("the row keeps expires_at %v, want null", expires)
			}
		})
	}

	t.Run("a suppression that never expires holds past the days of the settings", func(t *testing.T) {
		clock := platformtest.NewClockWithNanoseconds()
		later := newEnv(t, platformtest.Options{Clock: clock.Now})
		later.upload(findingsOf(t, 1))
		if rec := later.decide(later.admin, 1, suppressed("never", true, "recheck", "file")); rec.Code != http.StatusCreated {
			t.Fatalf("answered %d %q", rec.Code, rec.Body)
		}

		clock.Advance(3000 * 24 * time.Hour)
		later.viewer, _ = later.SignIn("vic", authz.Viewer)

		if got := later.suppressionOf(1); got.Suppression.Value != "suppressed" || got.Suppression.Expired != nil {
			t.Errorf("3,000 days after, the suppression is %+v, want it still in force", got.Suppression)
		}
	})
}

func TestATriagersNeverSuppressionIsRefused(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 2))
	forever := suppressed("never", true, "recheck", "row")

	rec := e.decide(e.triager, 1, forever)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("the triager's decision answered %d %q, want 403", rec.Code, rec.Body)
	}
	if body := platformtest.ProblemOf(t, rec); body["code"] != "decision.never-needs-admin" || body["title"] != "Only an admin decides that a decision never expires." {
		t.Errorf("problem %v, want decision.never-needs-admin with its words", body)
	}
	var held int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*) from decisions") })
	if held != 0 {
		t.Errorf("the refused decision left %d rows, want none", held)
	}

	t.Run("a triager's never with no re-check is refused as the admin's alone, not as a missing re-check", func(t *testing.T) {
		rec := e.decide(e.triager, 1, suppressed("never", true))

		if rec.Code != http.StatusForbidden || platformtest.ProblemOf(t, rec)["code"] != "decision.never-needs-admin" {
			t.Errorf("a triager's never with no re-check answered %d %q, want 403 decision.never-needs-admin", rec.Code, rec.Body)
		}
	})

	t.Run("the same suppression without never is recorded", func(t *testing.T) {
		if got := e.recorded(1, suppressed("recheck", "row")); got.ExpiresAt == nil {
			t.Error("the suppression has no expiry, want the settings' days")
		}
	})

	t.Run("a decision on an alias is refused as merged before never or its missing re-check is read", func(t *testing.T) {
		e.merged(2, 1)

		rec := e.decide(e.triager, 2, forever)

		if rec.Code != http.StatusConflict || platformtest.ProblemOf(t, rec)["code"] != "finding.merged" {
			t.Errorf("a triager's never on an alias answered %d %q, want 409 finding.merged", rec.Code, rec.Body)
		}
		if rec := e.decide(e.triager, 2, suppressed("recheck", "row")); rec.Code != http.StatusConflict || platformtest.ProblemOf(t, rec)["code"] != "finding.merged" {
			t.Errorf("a suppression of an alias answered %d %q, want 409 finding.merged", rec.Code, rec.Body)
		}
		for name, cookie := range map[string]*http.Cookie{"an admin's": e.admin, "a triager's": e.triager} {
			if rec := e.decide(cookie, 2, suppressed("never", true)); rec.Code != http.StatusConflict || platformtest.ProblemOf(t, rec)["code"] != "finding.merged" {
				t.Errorf("%s never with no re-check on an alias answered %d %q, want 409 finding.merged", name, rec.Code, rec.Body)
			}
		}
	})

	t.Run("never is for a suppression that holds", func(t *testing.T) {
		for name, cookie := range map[string]*http.Cookie{"an admin": e.admin, "a triager": e.triager} {
			rec := e.decide(cookie, 1, map[string]any{"axis": "suppression", "value": "none", "never": true})

			if rec.Code != http.StatusUnprocessableEntity || platformtest.ProblemOf(t, rec)["code"] != "decision.invalid" {
				t.Errorf("%s's never of a lifting answered %d %q, want 422 decision.invalid", name, rec.Code, rec.Body)
			}
		}
	})
}

func TestASuppressionTakesNoReasonNoPlacesAndOneOfTwoRechecks(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 3))
	rows := []struct {
		name  string
		body  map[string]any
		words string
	}{
		{"a reason", suppressed("reason", "mitigated"), "reason: a suppression takes none"},
		{"places", suppressed("locations", places(1)), "locations: only checked-elsewhere takes places"},
		{"a value of no suppression", map[string]any{"axis": "suppression", "value": "true"}, "value: the suppression is none or suppressed"},
		{"a re-check that is none of the two", suppressed("recheck", "date"), "recheck: row or file"},
		{"a re-check of a lifting", map[string]any{"axis": "suppression", "value": "none", "recheck": "row"}, "recheck: only a suppression takes one"},
		{"a re-check of a judgement", map[string]any{"axis": "judgement", "value": "true", "recheck": "row"}, "recheck: only a suppression takes one"},
		{"a re-check of the lifecycle", map[string]any{"axis": "lifecycle", "value": "resolved", "recheck": "file"}, "recheck: only a suppression takes one"},
	}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			rec := e.decide(e.triager, 1, row.body)

			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "decision.invalid" || problem["title"] != row.words {
				t.Errorf("answered %d %v, want 422 decision.invalid %q", rec.Code, problem, row.words)
			}
		})
	}

	t.Run("nothing was recorded", func(t *testing.T) {
		var held int
		e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*) from decisions") })
		if held != 0 {
			t.Errorf("the refused decisions left %d rows, want none", held)
		}
	})

	t.Run("a note is kept as any decision's is", func(t *testing.T) {
		if got := e.recorded(2, suppressed("recheck", "file", "note", "Tracked in the backlog.")); got.Note != "Tracked in the backlog." {
			t.Errorf("the suppression keeps the note %q, want the one written", got.Note)
		}
	})

	t.Run("a batch decides no suppression", func(t *testing.T) {
		rec := e.batch(e.triager, []map[string]any{item("alpha", 3)}, map[string]any{"axis": "suppression", "value": "suppressed"})

		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "decision.invalid" || problem["title"] != "axis: judgement or lifecycle" {
			t.Errorf("a batch of suppressions answered %d %v, want 422 decision.invalid", rec.Code, problem)
		}
	})
}

func TestASuppressionIsItsOwnChainAndThePageSaysWhatHolds(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 2))
	if got := e.suppressionOf(1); got.Suppression.Value != "none" || got.Suppression.Expired != nil {
		t.Fatalf("a finding no one suppressed reads %+v, want none", got.Suppression)
	}

	made := e.recorded(1, suppressed("recheck", "file"))
	judged := e.recorded(1, map[string]any{"axis": "judgement", "value": "true"})

	if judged.Supersedes != nil {
		t.Errorf("the judgement follows %v, want nothing: the axes are chains of their own", judged.Supersedes)
	}
	page := e.suppressionOf(1)
	if page.Suppression.Value != "suppressed" || page.Suppression.Expired != nil {
		t.Errorf("a suppressed finding reads %+v, want suppressed", page.Suppression)
	}
	if got := e.suppressionOf(2); got.Suppression.Value != "none" {
		t.Errorf("another finding reads %+v, want none: a suppression is of one finding", got.Suppression)
	}

	t.Run("a second suppression that does not follow the first is a conflict with it", func(t *testing.T) {
		rec := e.decide(e.triager, 1, suppressed("recheck", "row"))

		if rec.Code != http.StatusConflict || platformtest.ProblemOf(t, rec)["code"] != "decision.conflict" {
			t.Fatalf("answered %d %q, want 409 decision.conflict", rec.Code, rec.Body)
		}
		lost := decoded[struct{ Current decision }](t, rec)
		if lost.Current.ID != made.ID {
			t.Errorf("the conflict names %v, want the suppression that holds, %v", lost.Current.ID, made.ID)
		}
	})

	t.Run("lifting follows it, and the page says it is none", func(t *testing.T) {
		lifted := e.recorded(1, map[string]any{"axis": "suppression", "value": "none", "follows": made.ID, "note": "Fixed in 2.1."})

		page := e.suppressionOf(1)
		if page.Suppression.Value != "none" || page.Suppression.Expired != nil {
			t.Errorf("a finding whose suppression was lifted reads %+v, want none and not expired", page.Suppression)
		}
		byID := map[uuid.UUID]decision{}
		for _, d := range page.Decisions {
			byID[d.ID] = d
		}
		if got := byID[made.ID]; got.SupersededBy == nil || *got.SupersededBy != lifted.ID || got.DeciderType != "person" || got.Recheck != "file" {
			t.Errorf("the suppression is %+v, want one a person made, re-checked by the file, superseded by the lifting", got)
		}
		if got := byID[lifted.ID]; got.Value != "none" || got.DeciderType != "person" || got.Note != "Fixed in 2.1." {
			t.Errorf("the lifting is %+v, want a person's none with its note", got)
		}
	})
}

func TestAnExpiredSuppressionReturnsTheFindingToTheQueue(t *testing.T) {
	const day = 24 * time.Hour
	clock := platformtest.NewClockWithNanoseconds()
	e := newEnv(t, platformtest.Options{Clock: clock.Now})
	e.upload(findingsOf(t, 2))
	made := e.recorded(1, suppressed("recheck", "row"))

	if got := e.listed("status:open+judgement:undecided"); !slices.Equal(got, []int{2}) {
		t.Fatalf("a day after, the queue lists %v, want finding 2 alone: finding 1 is suppressed", got)
	}
	if got := e.listed("suppression:suppressed+status:all+judgement:all"); !slices.Equal(got, []int{1}) {
		t.Fatalf("suppression:suppressed lists %v, want finding 1", got)
	}

	clock.Advance(181 * day)

	if got := e.listed("status:open+judgement:undecided"); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("181 days after, the queue lists %v, want both findings: the suppression ended", got)
	}
	if got := e.listed("suppression:suppressed+status:all+judgement:all"); len(got) != 0 {
		t.Errorf("181 days after, suppression:suppressed lists %v, want none", got)
	}
	page := e.suppressionOf(1)
	if page.Suppression.Value != "none" || page.Suppression.Expired == nil || !page.Suppression.Expired.On.Equal(*made.ExpiresAt) {
		t.Errorf("181 days after, the suppression reads %+v, want none, expired on %v", page.Suppression, made.ExpiresAt)
	}

	// The expired suppression is still what the next decision follows: it is the last of its chain.
	next := e.recorded(1, suppressed("recheck", "row", "follows", made.ID))
	if next.Supersedes == nil || *next.Supersedes != made.ID {
		t.Errorf("the next suppression follows %v, want the expired one, %s", next.Supersedes, made.ID)
	}
	if got := e.listed("status:open+judgement:undecided"); !slices.Equal(got, []int{2}) {
		t.Errorf("after the next suppression, the queue lists %v, want finding 2 alone", got)
	}
}
