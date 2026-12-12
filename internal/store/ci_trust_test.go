package store_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	checkViolation      = "23514"
	foreignKeyViolation = "23503"
	uniqueViolation     = "23505"
)

// ciFixture is an organization with one project and one person, committed, which the rows of CI's
// trust hang from. The tests write through the app's role, bound to the organization, since that
// is the role that writes them in production.
type ciFixture struct {
	s       *store.Store
	org     uuid.UUID
	project uuid.UUID
	person  uuid.UUID
	app     *pgx.Conn
}

func newCIFixture(t *testing.T) ciFixture {
	t.Helper()
	d := dbtest.New(t)
	s := d.Store(t)
	f := ciFixture{s: s, org: s.Org(), project: uuid.New(), person: uuid.New(), app: d.Connect(t, d.AppConfig)}
	err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
		ctx := context.Background()
		if _, err := tx.Exec(ctx, `insert into principals (id, org_id, issuer, subject) values ($1, $2, 'https://issuer.example.com', 'ada')`, f.person, f.org); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into projects (id, org_id, slug, name) values ($1, $2, 'example', 'Example')`, f.project, f.org); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		t.Fatalf("writing the fixture: %v", err)
	}
	return f
}

// binding is one row of trust_bindings with every column a test may change.
type binding struct {
	id           uuid.UUID
	name         string
	issuer       string
	repository   string
	repositoryID int64
	ownerID      int64
	workflow     string
	events       []string
}

func (f ciFixture) validBinding() binding {
	return binding{
		id: uuid.New(), name: "example", issuer: "https://token.actions.example.com",
		repository: "example/project", repositoryID: 74, ownerID: 65,
		workflow: ".github/workflows/quorum.yml", events: []string{"push", "pull_request"},
	}
}

func (f ciFixture) insertBinding(tx pgx.Tx, b binding) error {
	_, err := tx.Exec(context.Background(), `
		insert into trust_bindings (id, org_id, project_id, name, issuer, repository, repository_id, owner_id, workflow, events, created_by)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		b.id, f.org, f.project, b.name, b.issuer, b.repository, b.repositoryID, b.ownerID, b.workflow, b.events, f.person)
	return err
}

// token is one row of submit_tokens with every column a test may change.
type token struct {
	project   uuid.UUID // the fixture's project when none is named
	hash      []byte
	bindingID *uuid.UUID
	personID  *uuid.UUID
	issuer    *string
	subjectID *string
}

func (f ciFixture) insertToken(tx pgx.Tx, k token) error {
	project := k.project
	if project == uuid.Nil {
		project = f.project
	}
	_, err := tx.Exec(context.Background(), `
		insert into submit_tokens (org_id, project_id, token_hash, binding_id, person_id, issuer, subject_id, expires_at)
		values ($1, $2, $3, $4, $5, $6, $7, now() + interval '10 minutes')`,
		f.org, project, k.hash, k.bindingID, k.personID, k.issuer, k.subjectID)
	return err
}

// insertProject is a second project of the fixture's organization.
func (f ciFixture) insertProject(tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(context.Background(), `insert into projects (id, org_id, slug, name) values ($1, $2, 'other', 'Other')`, id, f.org)
	return err
}

func hashOf(b byte) []byte {
	hash := make([]byte, 32)
	for i := range hash {
		hash[i] = b
	}
	return hash
}

// violationOf is the SQLSTATE and the constraint of the error a statement ended with.
func violationOf(err error) (code, constraint string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName
	}
	return "", ""
}

func TestATrustBindingRefusesAnEventOutsideTheFour(t *testing.T) {
	f := newCIFixture(t)

	for _, tc := range []struct {
		name   string
		events []string
		want   string
	}{
		{"push and pull_request", []string{"push", "pull_request"}, ""},
		{"all four", []string{"push", "pull_request", "workflow_dispatch", "schedule"}, ""},
		{"pull_request_target, which runs a fork's code with the base repository's secrets", []string{"pull_request_target"}, checkViolation},
		{"one of the four beside one that is not", []string{"push", "workflow_run"}, checkViolation},
		{"none", []string{}, checkViolation},
		{"a fifth, which can only be a repeat", []string{"push", "push", "pull_request", "schedule", "workflow_dispatch"}, checkViolation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := f.validBinding()
			b.events = tc.events
			err := bound(t, f.app, f.org, func(tx pgx.Tx) error { return f.insertBinding(tx, b) })
			if code, constraint := violationOf(err); code != tc.want || (tc.want != "" && constraint != "trust_bindings_events_check") {
				t.Errorf("events %v: the insert ended with %v (%s, %s), want %q on trust_bindings_events_check", tc.events, err, code, constraint, tc.want)
			}
		})
	}
}

func TestATrustBindingHoldsEachFieldToItsShape(t *testing.T) {
	f := newCIFixture(t)

	for _, tc := range []struct {
		name   string
		change func(*binding)
		want   string
	}{
		{"a name of a letter", func(b *binding) { b.name = "a" }, ""},
		{"a name of forty characters", func(b *binding) { b.name = "a123456789012345678901234567890123456789" }, ""},
		{"a name of forty-one", func(b *binding) { b.name = "a1234567890123456789012345678901234567890" }, checkViolation},
		{"a name in capitals", func(b *binding) { b.name = "Release" }, checkViolation},
		{"a name that starts with a dash", func(b *binding) { b.name = "-release" }, checkViolation},
		{"a name that is empty", func(b *binding) { b.name = "" }, checkViolation},
		{"a repository of owner and name", func(b *binding) { b.repository = "Example-Org/pro_ject.v2" }, ""},
		{"a repository with no owner", func(b *binding) { b.repository = "project" }, checkViolation},
		{"a repository with a host", func(b *binding) { b.repository = "github.com/example/project" }, checkViolation},
		{"a repository with a space", func(b *binding) { b.repository = "example/my project" }, checkViolation},
		{"a repository id of none", func(b *binding) { b.repositoryID = 0 }, checkViolation},
		{"an owner id below none", func(b *binding) { b.ownerID = -1 }, checkViolation},
		{"a workflow with the yaml extension", func(b *binding) { b.workflow = ".github/workflows/quorum.yaml" }, ""},
		{"a workflow outside the workflows' directory", func(b *binding) { b.workflow = "scripts/quorum.yml" }, checkViolation},
		{"a workflow in a subdirectory", func(b *binding) { b.workflow = ".github/workflows/sub/quorum.yml" }, checkViolation},
		{"a workflow that is no yaml", func(b *binding) { b.workflow = ".github/workflows/quorum.sh" }, checkViolation},
		{"a workflow with a ref", func(b *binding) { b.workflow = ".github/workflows/quorum.yml@refs/heads/main" }, checkViolation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := f.validBinding()
			tc.change(&b)
			err := bound(t, f.app, f.org, func(tx pgx.Tx) error { return f.insertBinding(tx, b) })
			if code, _ := violationOf(err); code != tc.want {
				t.Errorf("the insert ended with %v (%s), want %q", err, code, tc.want)
			}
		})
	}

	t.Run("two bindings of one name in one project", func(t *testing.T) {
		b := f.validBinding()
		twin := f.validBinding()
		err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
			if err := f.insertBinding(tx, b); err != nil {
				return err
			}
			return f.insertBinding(tx, twin)
		})
		if code, _ := violationOf(err); code != uniqueViolation {
			t.Errorf("the second insert ended with %v, want a unique violation", err)
		}
	})
}

func TestASubmitTokenNamesABindingOrAPersonNeverBoth(t *testing.T) {
	f := newCIFixture(t)
	b := f.validBinding()
	issuer, subject := "https://token.actions.example.com", "jti-1"

	for _, tc := range []struct {
		name       string
		k          token
		want       string
		constraint string
	}{
		{"a binding alone", token{hash: hashOf(1), bindingID: &b.id, issuer: &issuer, subjectID: &subject}, "", ""},
		{"a person alone", token{hash: hashOf(2), personID: &f.person}, "", ""},
		{"both", token{hash: hashOf(3), bindingID: &b.id, personID: &f.person, issuer: &issuer, subjectID: &subject}, checkViolation, "submit_tokens_binding_xor_person"},
		{"neither", token{hash: hashOf(4)}, checkViolation, "submit_tokens_binding_xor_person"},
		{"a hash of 31 bytes", token{hash: hashOf(5)[:31], personID: &f.person}, checkViolation, "submit_tokens_token_hash_check"},
		{"a hash of 33 bytes", token{hash: append(hashOf(6), 0), personID: &f.person}, checkViolation, "submit_tokens_token_hash_check"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
				if err := f.insertBinding(tx, b); err != nil {
					return err
				}
				return f.insertToken(tx, tc.k)
			})
			if code, constraint := violationOf(err); code != tc.want || constraint != tc.constraint {
				t.Errorf("the insert ended with %v (%s, %s), want %q on %q", err, code, constraint, tc.want, tc.constraint)
			}
		})
	}

	t.Run("a hash another token holds", func(t *testing.T) {
		err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
			if err := f.insertToken(tx, token{hash: hashOf(7), personID: &f.person}); err != nil {
				return err
			}
			return f.insertToken(tx, token{hash: hashOf(7), personID: &f.person})
		})
		if code, _ := violationOf(err); code != uniqueViolation {
			t.Errorf("the second insert ended with %v, want a unique violation", err)
		}
	})
}

func TestACITokensSubjectIdIsUniquePerIssuer(t *testing.T) {
	f := newCIFixture(t)
	b := f.validBinding()
	issuer, other, subject := "https://token.actions.example.com", "https://token.other.example.com", "jti-1"

	t.Run("the same subject id of the same issuer", func(t *testing.T) {
		err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
			if err := f.insertBinding(tx, b); err != nil {
				return err
			}
			if err := f.insertToken(tx, token{hash: hashOf(1), bindingID: &b.id, issuer: &issuer, subjectID: &subject}); err != nil {
				return err
			}
			return f.insertToken(tx, token{hash: hashOf(2), bindingID: &b.id, issuer: &issuer, subjectID: &subject})
		})
		if code, _ := violationOf(err); code != uniqueViolation {
			t.Errorf("the second insert ended with %v, want a unique violation: a token that was exchanged twice would be a replay", err)
		}
	})

	t.Run("the same subject id of another issuer", func(t *testing.T) {
		err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
			if err := f.insertBinding(tx, b); err != nil {
				return err
			}
			if err := f.insertToken(tx, token{hash: hashOf(1), bindingID: &b.id, issuer: &issuer, subjectID: &subject}); err != nil {
				return err
			}
			return f.insertToken(tx, token{hash: hashOf(2), bindingID: &b.id, issuer: &other, subjectID: &subject})
		})
		if err != nil {
			t.Errorf("another issuer's token of the same subject id was refused: %v", err)
		}
	})

	t.Run("two tokens of people, which name no subject id", func(t *testing.T) {
		err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
			if err := f.insertToken(tx, token{hash: hashOf(1), personID: &f.person}); err != nil {
				return err
			}
			return f.insertToken(tx, token{hash: hashOf(2), personID: &f.person})
		})
		if err != nil {
			t.Errorf("a person's second token was refused: %v", err)
		}
	})
}

func TestAnotherOrganizationsBindingsAreInvisible(t *testing.T) {
	ctx := context.Background()
	d := dbtest.New(t)
	s := d.Store(t)
	ours, theirs := s.Org(), d.SecondOrg(t)
	seed(t, d, ours)
	seed(t, d, theirs)
	owner := d.Connect(t, d.OwnerConfig)
	ownRows := func(org uuid.UUID) (project uuid.UUID, tokenHash []byte) {
		t.Helper()
		err := bound(t, owner, org, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "select b.project_id, t.token_hash from trust_bindings b join submit_tokens t on t.binding_id = b.id").Scan(&project, &tokenHash)
		})
		if err != nil {
			t.Fatal(err)
		}
		return project, tokenHash
	}
	ourProject, ourHash := ownRows(ours)
	theirProject, theirHash := ownRows(theirs)

	err := s.WithOrg(ctx, func(q *db.Queries) error {
		if own, err := q.ListTrustBindings(ctx, ourProject); err != nil || len(own) != 1 {
			t.Errorf("the organization's own project lists %d bindings (%v), want its one", len(own), err)
		}
		if other, err := q.ListTrustBindings(ctx, theirProject); err != nil || len(other) != 0 {
			t.Errorf("another organization's project lists %d bindings (%v), want none", len(other), err)
		}
		if _, err := q.GetTrustBinding(ctx, db.GetTrustBindingParams{ProjectID: theirProject, Name: "example"}); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("another organization's binding was read: %v, want no row", err)
		}
		if n, err := q.CountTrustBindings(ctx, theirProject); err != nil || n != 0 {
			t.Errorf("another organization's bindings count %d (%v), want none", n, err)
		}
		if other, err := q.TrustBindingsOfIssuer(ctx, db.TrustBindingsOfIssuerParams{ProjectID: theirProject, Issuer: "https://token.actions.example.com"}); err != nil || len(other) != 0 {
			t.Errorf("another organization's bindings of the issuer are %d (%v), want none", len(other), err)
		}
		if _, err := q.SubmitTokenByHash(ctx, ourHash); err != nil {
			t.Errorf("the organization's own token was not found: %v", err)
		}
		if _, err := q.SubmitTokenByHash(ctx, theirHash); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("another organization's token was found: %v, want no row", err)
		}
		if _, err := q.DeleteTrustBinding(ctx, db.DeleteTrustBindingParams{ProjectID: theirProject, Name: "example"}); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("another organization's binding was deleted: %v, want no row", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := countBound(t, owner, theirs, "select count(*) from trust_bindings"); n != 1 {
		t.Errorf("another organization holds %d bindings after the delete, want its one", n)
	}
}

func (f ciFixture) upsert(t *testing.T, q *db.Queries, b binding, by uuid.UUID) db.TrustBinding {
	t.Helper()
	row, err := q.UpsertTrustBinding(context.Background(), db.UpsertTrustBindingParams{
		ProjectID: f.project, Name: b.name, Issuer: b.issuer, Repository: b.repository, RepositoryID: b.repositoryID,
		OwnerID: b.ownerID, Workflow: b.workflow, Events: b.events, CreatedBy: by,
	})
	if err != nil {
		t.Fatalf("upserting the binding %s: %v", b.name, err)
	}
	return row
}

func TestAnUpsertOfAnExistingNameKeepsTheBindingsIdentity(t *testing.T) {
	ctx := context.Background()
	f := newCIFixture(t)
	other := uuid.New()
	err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into principals (id, org_id, issuer, subject) values ($1, $2, 'https://issuer.example.com', 'grace')`, other, f.org); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		t.Fatal(err)
	}

	// Two transactions, since a transaction's now() is the one time it started.
	var first, second db.TrustBinding
	if err := f.s.WithOrg(ctx, func(q *db.Queries) error {
		first = f.upsert(t, q, f.validBinding(), f.person)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	moved := f.validBinding()
	moved.workflow, moved.events, moved.repositoryID = ".github/workflows/review.yml", []string{"schedule"}, 75
	if err := f.s.WithOrg(ctx, func(q *db.Queries) error {
		second = f.upsert(t, q, moved, other)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if first.CreatedBy != f.person || first.Workflow != ".github/workflows/quorum.yml" {
		t.Errorf("the first upsert is %+v, want a binding made by the person who made it", first)
	}
	if second.ID != first.ID {
		t.Errorf("the second upsert of the same name is %+v, want the first's row", second)
	}
	if second.Workflow != moved.workflow || second.RepositoryID != 75 || !slices.Equal(second.Events, moved.events) {
		t.Errorf("the second upsert kept %s, %d, %v, want what it gave", second.Workflow, second.RepositoryID, second.Events)
	}
	if second.CreatedBy != f.person || !second.CreatedAt.Equal(first.CreatedAt) || !second.UpdatedAt.After(first.UpdatedAt) {
		t.Errorf("the second upsert is by %s, created %v, updated %v, want the first's author and creation, and a later update", second.CreatedBy, second.CreatedAt, second.UpdatedAt)
	}
}

func TestTheBindingsOfAProjectAreListedCountedAndDeletedByName(t *testing.T) {
	ctx := context.Background()
	f := newCIFixture(t)

	err := f.s.WithOrg(ctx, func(q *db.Queries) error {
		release, nightly := f.validBinding(), f.validBinding()
		release.name, nightly.name = "release", "nightly"
		nightly.issuer = "https://token.other.example.com"
		f.upsert(t, q, release, f.person)
		f.upsert(t, q, nightly, f.person)

		listed, err := q.ListTrustBindings(ctx, f.project)
		if err != nil || len(listed) != 2 || listed[0].Name != "nightly" || listed[1].Name != "release" {
			t.Errorf("ListTrustBindings is %+v (%v), want nightly then release", listed, err)
		}
		if n, err := q.CountTrustBindings(ctx, f.project); err != nil || n != 2 {
			t.Errorf("CountTrustBindings is %d (%v), want 2", n, err)
		}
		ofIssuer, err := q.TrustBindingsOfIssuer(ctx, db.TrustBindingsOfIssuerParams{ProjectID: f.project, Issuer: release.issuer})
		if err != nil || len(ofIssuer) != 1 || ofIssuer[0].Name != "release" {
			t.Errorf("TrustBindingsOfIssuer is %+v (%v), want release alone", ofIssuer, err)
		}
		got, err := q.GetTrustBinding(ctx, db.GetTrustBindingParams{ProjectID: f.project, Name: "release"})
		if err != nil || got.Repository != "example/project" || got.RepositoryID != 74 || got.OwnerID != 65 {
			t.Errorf("GetTrustBinding is %+v (%v), want the release binding", got, err)
		}
		if id, err := q.DeleteTrustBinding(ctx, db.DeleteTrustBindingParams{ProjectID: f.project, Name: "release"}); err != nil || id != got.ID {
			t.Errorf("DeleteTrustBinding returned %s (%v), want the deleted binding's id %s", id, err, got.ID)
		}
		if _, err := q.DeleteTrustBinding(ctx, db.DeleteTrustBindingParams{ProjectID: f.project, Name: "release"}); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("a second delete returned %v, want no row", err)
		}
		if n, err := q.CountTrustBindings(ctx, f.project); err != nil || n != 1 {
			t.Errorf("CountTrustBindings after the delete is %d (%v), want 1", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestASubmitTokenIsFoundByItsHashOnlyWhileItLasts(t *testing.T) {
	ctx := context.Background()
	f := newCIFixture(t)
	now := time.Now()
	issuer, subject := "https://token.actions.example.com", "jti-1"

	err := f.s.WithOrg(ctx, func(q *db.Queries) error {
		binding := f.upsert(t, q, f.validBinding(), f.person)
		insert := func(hash byte, bindingID, personID *uuid.UUID, subjectID *string, expires time.Time) {
			t.Helper()
			var iss *string
			if subjectID != nil {
				iss = &issuer
			}
			if _, err := q.InsertSubmitToken(ctx, db.InsertSubmitTokenParams{
				ProjectID: f.project, TokenHash: hashOf(hash), BindingID: bindingID, PersonID: personID,
				Issuer: iss, SubjectID: subjectID, Claims: []byte(`{"event":"push"}`), ExpiresAt: expires,
			}); err != nil {
				t.Fatalf("inserting the token %d: %v", hash, err)
			}
		}
		insert(1, &binding.ID, nil, &subject, now.Add(10*time.Minute))
		insert(2, nil, &f.person, nil, now.Add(10*time.Minute))
		insert(3, nil, &f.person, nil, now.Add(-time.Minute))

		live, err := q.SubmitTokenByHash(ctx, hashOf(1))
		if err != nil || live.BindingID == nil || *live.BindingID != binding.ID || live.PersonID != nil || string(live.Claims) != `{"event": "push"}` {
			t.Errorf("SubmitTokenByHash of a live CI token is %+v (%v), want its binding and its claims", live, err)
		}
		if person, err := q.SubmitTokenByHash(ctx, hashOf(2)); err != nil || person.PersonID == nil || *person.PersonID != f.person || person.BindingID != nil {
			t.Errorf("SubmitTokenByHash of a person's token is %+v (%v), want the person", person, err)
		}
		if _, err := q.SubmitTokenByHash(ctx, hashOf(3)); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("SubmitTokenByHash of an expired token returned %v, want no row: an expired token is not one", err)
		}
		if _, err := q.SubmitTokenByHash(ctx, hashOf(4)); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("SubmitTokenByHash of an unknown hash returned %v, want no row", err)
		}

		if n, err := q.DeleteExpiredSubmitTokens(ctx, now); err != nil || n != 1 {
			t.Errorf("DeleteExpiredSubmitTokens deleted %d (%v), want the one expired token", n, err)
		}
		if err := q.DeleteSubmitTokensOfBinding(ctx, binding.ID); err != nil {
			t.Errorf("DeleteSubmitTokensOfBinding: %v", err)
		}
		if _, err := q.SubmitTokenByHash(ctx, hashOf(1)); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("the binding's token survived the deletion of the binding's tokens: %v", err)
		}
		if _, err := q.SubmitTokenByHash(ctx, hashOf(2)); err != nil {
			t.Errorf("a person's token went with a binding's: %v", err)
		}
		if _, err := q.DeleteTrustBinding(ctx, db.DeleteTrustBindingParams{ProjectID: f.project, Name: "example"}); err != nil {
			t.Errorf("a binding with no token left could not be deleted: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A binding that is changed ends its tokens and keeps them: the subject id each recorded still holds the
// issuer's token it was exchanged for, which an exchange of the same token would meet.
func TestExpiringTheTokensOfABindingEndsThemAndKeepsTheirRecords(t *testing.T) {
	ctx := context.Background()
	f := newCIFixture(t)
	issuer := "https://token.actions.example.com"
	subjects := map[byte]string{1: "jti-1", 2: "jti-2", 3: "jti-3"}
	var ours, theirs db.TrustBinding
	err := f.s.WithOrg(ctx, func(q *db.Queries) error {
		other := f.validBinding()
		other.name = "other"
		ours, theirs = f.upsert(t, q, f.validBinding(), f.person), f.upsert(t, q, other, f.person)
		insert := func(hash byte, binding uuid.UUID, expires time.Time) {
			t.Helper()
			subject := subjects[hash]
			if _, err := q.InsertSubmitToken(ctx, db.InsertSubmitTokenParams{
				ProjectID: f.project, TokenHash: hashOf(hash), BindingID: &binding, Issuer: &issuer, SubjectID: &subject, ExpiresAt: expires,
			}); err != nil {
				t.Fatalf("inserting the token %d: %v", hash, err)
			}
		}
		insert(1, ours.ID, time.Now().Add(10*time.Minute))
		insert(2, ours.ID, time.Now().Add(-2*time.Hour))
		insert(3, theirs.ID, time.Now().Add(10*time.Minute))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = f.s.WithOrg(ctx, func(q *db.Queries) error { return q.ExpireSubmitTokensOfBinding(ctx, ours.ID) })
	if err != nil {
		t.Fatalf("ExpireSubmitTokensOfBinding: %v", err)
	}

	err = f.s.WithOrgRead(ctx, func(q *db.Queries) error {
		if _, err := q.SubmitTokenByHash(ctx, hashOf(1)); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("the binding's token is still found after it ended: %v, want no row", err)
		}
		if _, err := q.SubmitTokenByHash(ctx, hashOf(3)); err != nil {
			t.Errorf("another binding's token ended with this one's: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for hash, want := range map[byte]int{1: 1, 2: 1, 3: 1} {
		if got := countBound(t, f.app, f.org, "select count(*) from submit_tokens where token_hash = $1", hashOf(hash)); got != want {
			t.Errorf("%d rows of the token %d are kept, want %d: ending a token deletes nothing", got, hash, want)
		}
	}
	if n := countBound(t, f.app, f.org, "select count(*) from submit_tokens where token_hash = $1 and expires_at <= now() and expires_at > now() - interval '1 minute'", hashOf(1)); n != 1 {
		t.Errorf("the ended token's expiry is not the time it ended at")
	}
	if n := countBound(t, f.app, f.org, "select count(*) from submit_tokens where token_hash = $1 and expires_at < now() - interval '1 hour'", hashOf(2)); n != 1 {
		t.Errorf("a token that had ended already was moved: it is left as it was")
	}
	err = bound(t, f.app, f.org, func(tx pgx.Tx) error {
		return f.insertToken(tx, token{hash: hashOf(9), bindingID: &ours.ID, issuer: &issuer, subjectID: new(subjects[1])})
	})
	if code, constraint := violationOf(err); code != uniqueViolation || constraint != "submit_tokens_replay_key" {
		t.Errorf("a second token for the subject id of the ended one ended with %v (%s, %s), want the replay key's refusal", err, code, constraint)
	}
}

// A transaction that began before a binding's replace, and reads a token after the replace committed, must not find the
// token: the replace ended it at its own start, which is later than this transaction's, and a read at this transaction's
// start would still call it live. The read is of the statement's time.
func TestAHeldTokenEndedByAReplaceThatBeganLaterIsNotFound(t *testing.T) {
	ctx := context.Background()
	f := newCIFixture(t)
	issuer, subject := "https://token.actions.example.com", "jti-1"
	var tokenID, bindingID uuid.UUID
	err := f.s.WithOrg(ctx, func(q *db.Queries) error {
		bindingID = f.upsert(t, q, f.validBinding(), f.person).ID
		var err error
		tokenID, err = q.InsertSubmitToken(ctx, db.InsertSubmitTokenParams{
			ProjectID: f.project, TokenHash: hashOf(1), BindingID: &bindingID, Issuer: &issuer, SubjectID: &subject,
			ExpiresAt: time.Now().Add(10 * time.Minute),
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	err = f.s.WithOrg(ctx, func(q *db.Queries) error {
		// The replace begins after this transaction did, so that its time is the later of the two. Nothing is held before it:
		// the share lock a hold takes would make the replace wait for this transaction, which waits for it.
		time.Sleep(5 * time.Millisecond)
		if err := f.s.WithOrg(ctx, func(replace *db.Queries) error { return replace.ExpireSubmitTokensOfBinding(ctx, bindingID) }); err != nil {
			t.Fatalf("ExpireSubmitTokensOfBinding: %v", err)
		}
		if _, err := q.HoldLiveSubmitToken(ctx, tokenID); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("the token a replace ended before this statement is held: %v, want no row", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The app's role may move a token's expiry and nothing else of it: a token's hash, binding and subject are what it
// is, and an update that rewrote them would make it another's.
func TestTheAppRoleUpdatesOnlyTheExpiryOfASubmitToken(t *testing.T) {
	f := newCIFixture(t)
	var updatable []string
	err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
		rows, err := tx.Query(context.Background(), `
			select attname from pg_attribute
			where attrelid = 'public.submit_tokens'::regclass and attnum > 0 and not attisdropped
				and has_column_privilege(attrelid, attnum, 'UPDATE') order by attname`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			updatable = append(updatable, name)
		}
		return rows.Err()
	})
	if err != nil || !slices.Equal(updatable, []string{"expires_at"}) {
		t.Errorf("the app's role may update %v (%v) of a submit token, want expires_at alone", updatable, err)
	}

	err = bound(t, f.app, f.org, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "update submit_tokens set token_hash = token_hash where false")
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "permission denied for table submit_tokens") {
		t.Errorf("an update of a token's hash ended with %v, want permission denied", err)
	}
}

func TestLastCIRunIsTheNewestRunOfCI(t *testing.T) {
	ctx := context.Background()
	f := newCIFixture(t)

	err := f.s.WithOrg(ctx, func(q *db.Queries) error {
		if _, err := q.LastCIRun(ctx, f.project); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("LastCIRun of a project with no run returned %v, want no row", err)
		}
		insert := func(number int32, provenance string, claims []byte) {
			t.Helper()
			if _, err := q.InsertRun(ctx, db.InsertRunParams{
				ProjectID: f.project, Number: number, Provenance: provenance, QuorumVersion: "0.19.0",
				Digest: hashOf(byte(number)), BytesGz: []byte{0}, SizeBytes: 2, Claims: claims,
			}); err != nil {
				t.Fatalf("inserting run %d: %v", number, err)
			}
		}
		insert(1, "upload", nil)
		if _, err := q.LastCIRun(ctx, f.project); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("LastCIRun of a project with an upload alone returned %v, want no row", err)
		}
		insert(2, "ci", []byte(`{"repository":"example/project"}`))
		insert(3, "ci", []byte(`{"repository":"example/project"}`))
		insert(4, "upload", nil)

		last, err := q.LastCIRun(ctx, f.project)
		if err != nil || last.Number != 3 || last.ReceivedAt.IsZero() {
			t.Errorf("LastCIRun is %+v (%v), want run 3 and when it was received", last, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var provenance string
	var claims []byte
	err = bound(t, f.app, f.org, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "select provenance, claims from runs where project_id = $1 and number = 2", f.project).Scan(&provenance, &claims)
	})
	if err != nil || provenance != "ci" || string(claims) != `{"repository": "example/project"}` {
		t.Errorf("run 2 is %q with claims %s (%v), want ci with what it was given", provenance, claims, err)
	}
	var withoutClaims []int32
	err = bound(t, f.app, f.org, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "select coalesce(array_agg(number order by number), '{}') from runs where project_id = $1 and claims is null", f.project).Scan(&withoutClaims)
	})
	if err != nil || !slices.Equal(withoutClaims, []int32{1, 4}) {
		t.Errorf("the runs with a null claims are %v (%v), want the two uploads, 1 and 4: a run nobody's CI submitted has none, which is a null and not a JSON null", withoutClaims, err)
	}
}

// A binding's token that named no issuer or no subject id would sit outside the key that refuses a
// second exchange of one token, since a null is never equal to another: the schema refuses it.
func TestABindingsTokenMustCarryWhatTheReplayGuardKeysOn(t *testing.T) {
	f := newCIFixture(t)
	b := f.validBinding()
	issuer, subject := "https://token.actions.example.com", "jti-1"
	const replayKey = "submit_tokens_binding_carries_replay_key"

	for _, tc := range []struct {
		name       string
		k          token
		want       string
		constraint string
	}{
		{"an issuer and a subject id", token{hash: hashOf(1), bindingID: &b.id, issuer: &issuer, subjectID: &subject}, "", ""},
		{"no issuer", token{hash: hashOf(2), bindingID: &b.id, subjectID: &subject}, checkViolation, replayKey},
		{"no subject id", token{hash: hashOf(3), bindingID: &b.id, issuer: &issuer}, checkViolation, replayKey},
		{"neither", token{hash: hashOf(4), bindingID: &b.id}, checkViolation, replayKey},
		{"a person's token with neither, which no key guards", token{hash: hashOf(5), personID: &f.person}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
				if err := f.insertBinding(tx, b); err != nil {
					return err
				}
				return f.insertToken(tx, tc.k)
			})
			if code, constraint := violationOf(err); code != tc.want || constraint != tc.constraint {
				t.Errorf("the insert ended with %v (%s, %s), want %q on %q", err, code, constraint, tc.want, tc.constraint)
			}
		})
	}
}

// The key of submit_tokens holds an issuer and a subject id whole, and an entry of a btree holds at
// most 2704 bytes, so each is bounded by the schema, in bytes: a character is up to four.
func TestAnIssuerAndASubjectIdAreBoundedInBytes(t *testing.T) {
	f := newCIFixture(t)
	twoBytes := string(rune(0xe9))
	issuer, subject := "https://token.actions.example.com", "jti-1"

	insertIssuer := func(table string) func(pgx.Tx, string) error {
		return func(tx pgx.Tx, value string) error {
			b := f.validBinding()
			if table == "trust_bindings" {
				b.issuer = value
				return f.insertBinding(tx, b)
			}
			if err := f.insertBinding(tx, b); err != nil {
				return err
			}
			return f.insertToken(tx, token{hash: hashOf(1), bindingID: &b.id, issuer: &value, subjectID: &subject})
		}
	}
	insertSubject := func(tx pgx.Tx, value string) error {
		b := f.validBinding()
		if err := f.insertBinding(tx, b); err != nil {
			return err
		}
		return f.insertToken(tx, token{hash: hashOf(1), bindingID: &b.id, issuer: &issuer, subjectID: &value})
	}

	for _, column := range []struct {
		name, constraint string
		max              int
		insert           func(pgx.Tx, string) error
	}{
		{"an issuer of a binding", "trust_bindings_issuer_check", 512, insertIssuer("trust_bindings")},
		{"an issuer of a token", "submit_tokens_issuer_check", 512, insertIssuer("submit_tokens")},
		{"a subject id of a token", "submit_tokens_subject_id_check", 256, insertSubject},
	} {
		for _, tc := range []struct {
			name  string
			value string
			fails bool
		}{
			{"at the bound", strings.Repeat("a", column.max), false},
			{"one byte over", strings.Repeat("a", column.max+1), true},
			{"empty", "", true},
			{"two-byte characters, at the bound in bytes", strings.Repeat(twoBytes, column.max/2), false},
			{"two-byte characters, one character over in bytes", strings.Repeat(twoBytes, column.max/2+1), true},
		} {
			t.Run(column.name+" "+tc.name, func(t *testing.T) {
				err := bound(t, f.app, f.org, func(tx pgx.Tx) error { return column.insert(tx, tc.value) })
				code, constraint := violationOf(err)
				switch {
				case tc.fails && (code != checkViolation || constraint != column.constraint):
					t.Errorf("the insert ended with %v (%s, %s), want a violation of %s", err, code, constraint, column.constraint)
				case !tc.fails && err != nil:
					t.Errorf("the insert was refused: %v", err)
				}
			})
		}
	}

	t.Run("the longest key the bounds let through is stored", func(t *testing.T) {
		b := f.validBinding()
		longIssuer, longSubject := strings.Repeat("i", 512), strings.Repeat("s", 256)
		err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
			if err := f.insertBinding(tx, b); err != nil {
				return err
			}
			return f.insertToken(tx, token{hash: hashOf(1), bindingID: &b.id, issuer: &longIssuer, subjectID: &longSubject})
		})
		if err != nil {
			t.Errorf("a token at both bounds was refused: %v", err)
		}
	})
}

// A foreign key reads its table past row-level security, so the schema is what holds a token to the
// project of its binding: a token of one project cannot name the binding of another.
func TestATokenNamesOnlyABindingOfItsOwnProject(t *testing.T) {
	f := newCIFixture(t)
	b := f.validBinding()
	other := uuid.New()
	issuer, subject := "https://token.actions.example.com", "jti-1"

	for _, tc := range []struct {
		name       string
		k          token
		want       string
		constraint string
	}{
		{"a binding of its own project", token{hash: hashOf(1), bindingID: &b.id, issuer: &issuer, subjectID: &subject}, "", ""},
		{"a binding of another project of the organization", token{project: other, hash: hashOf(2), bindingID: &b.id, issuer: &issuer, subjectID: &subject}, foreignKeyViolation, "submit_tokens_binding_id_project_id_fkey"},
		{"a binding that does not exist", token{hash: hashOf(3), bindingID: new(uuid.New()), issuer: &issuer, subjectID: &subject}, foreignKeyViolation, "submit_tokens_binding_id_project_id_fkey"},
		{"a person's token of another project, which has no binding to hold it to", token{project: other, hash: hashOf(4), personID: &f.person}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
				if err := f.insertProject(tx, other); err != nil {
					return err
				}
				if err := f.insertBinding(tx, b); err != nil {
					return err
				}
				return f.insertToken(tx, tc.k)
			})
			if code, constraint := violationOf(err); code != tc.want || constraint != tc.constraint {
				t.Errorf("the insert ended with %v (%s, %s), want %q on %q", err, code, constraint, tc.want, tc.constraint)
			}
		})
	}
}

// Nothing cascades: the tokens of a binding are deleted first, in the transaction that deletes the
// binding, and a delete that forgets them is refused rather than taking the tokens silently.
func TestABindingThatStillHasTokensIsNotDeleted(t *testing.T) {
	ctx := context.Background()
	f := newCIFixture(t)
	issuer, subject := "https://token.actions.example.com", "jti-1"
	var binding db.TrustBinding
	if err := f.s.WithOrg(ctx, func(q *db.Queries) error {
		binding = f.upsert(t, q, f.validBinding(), f.person)
		_, err := q.InsertSubmitToken(ctx, db.InsertSubmitTokenParams{
			ProjectID: f.project, TokenHash: hashOf(1), BindingID: &binding.ID, Issuer: &issuer, SubjectID: &subject,
			ExpiresAt: time.Now().Add(10 * time.Minute),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	byName := db.DeleteTrustBindingParams{ProjectID: f.project, Name: "example"}

	err := f.s.WithOrg(ctx, func(q *db.Queries) error {
		_, err := q.DeleteTrustBinding(ctx, byName)
		return err
	})
	if code, constraint := violationOf(err); code != foreignKeyViolation || constraint != "submit_tokens_binding_id_project_id_fkey" {
		t.Fatalf("deleting a binding that has a token ended with %v (%s, %s), want the foreign key's refusal", err, code, constraint)
	}
	err = f.s.WithOrgRead(ctx, func(q *db.Queries) error {
		if _, err := q.GetTrustBinding(ctx, db.GetTrustBindingParams{ProjectID: f.project, Name: "example"}); err != nil {
			t.Errorf("the refused delete took the binding: %v", err)
		}
		if _, err := q.SubmitTokenByHash(ctx, hashOf(1)); err != nil {
			t.Errorf("the refused delete took the token: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = f.s.WithOrg(ctx, func(q *db.Queries) error {
		if err := q.DeleteSubmitTokensOfBinding(ctx, binding.ID); err != nil {
			return err
		}
		_, err := q.DeleteTrustBinding(ctx, byName)
		return err
	})
	if err != nil {
		t.Errorf("deleting the tokens and then the binding: %v", err)
	}
}
