package audit_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

var began = time.Date(2026, 12, 23, 9, 30, 0, 123456000, time.UTC)

func person() audit.Actor { return audit.Actor{Type: audit.Person, ID: uuid.New()} }

func record(t *testing.T, s *store.Store, at time.Time, e audit.Entry) {
	t.Helper()
	if err := s.WithOrg(t.Context(), func(q *db.Queries) error { return audit.Append(t.Context(), q, at, e) }); err != nil {
		t.Fatalf("recording %s: %v", e.Action, err)
	}
}

// chain is the entries the organization holds, in their order, as a reader finds them.
func chain(t *testing.T, s *store.Store) []audit.Recorded {
	t.Helper()
	var read []audit.Recorded
	err := s.WithOrgRead(t.Context(), func(q *db.Queries) error {
		var err error
		read, err = audit.Read(t.Context(), q, 0, 10_000)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return read
}

// holds checks a chain as a reader with nothing but the entries would: numbered from 1 with no gap, each hash its content's, each
// entry following the one before.
func holds(t *testing.T, read []audit.Recorded) {
	t.Helper()
	var before audit.Hash
	for i, entry := range read {
		sum, err := entry.Sum()
		if err != nil {
			t.Fatalf("entry %d: %v", entry.Seq, err)
		}
		if entry.Seq != int64(i+1) || entry.Prev != before || entry.Hash != sum {
			t.Fatalf("entry %d is numbered %d, follows %x (want %x) and holds %x (want %x)", i+1, entry.Seq, entry.Prev, before, entry.Hash, sum)
		}
		before = entry.Hash
	}
}

// Every action, with every key it may hold: what is hashed is what a reader of the database computes again, whatever jsonb does
// to the order of the keys and to the text.
func TestAnEntryReadBackHashesToWhatWasWritten(t *testing.T) {
	s := dbtest.New(t).Store(t)
	texts := []string{"payments", "", "a\"b\\c</script>\n\t", string(rune(0x1F600)) + string(rune(0x1D11E)), "e" + string(rune(0x301)), strings.Repeat(string(rune(0xE9)), 512)}
	var written []audit.Entry
	for i, action := range slices.Sorted(maps.Keys(audit.Details)) {
		detail := map[string]any{}
		for j, key := range slices.Sorted(maps.Keys(audit.Details[action])) {
			switch audit.Details[action][key] {
			case audit.Text:
				detail[key] = texts[(i+j)%len(texts)]
			case audit.Whole:
				detail[key] = int64(1)<<53 - int64(j)
			case audit.Flag:
				detail[key] = j%2 == 0
			}
		}
		written = append(written, audit.Entry{Actor: person(), Action: action, ObjectType: "project", ObjectID: uuid.NewString(), Project: uuid.New(), Detail: detail})
	}
	written = append(written,
		audit.Entry{Actor: audit.Actor{Type: audit.CI, ID: uuid.New()}, Action: audit.RunReceived, ObjectType: "run", ObjectID: "1", Detail: map[string]any{"run": 1}},
		audit.Entry{Actor: audit.Actor{Type: audit.Rule}, Action: audit.RulesApplied, ObjectType: "run", ObjectID: "1"},
		audit.Entry{Actor: audit.Actor{Type: audit.Platform}, Action: audit.MemberRoleChanged, ObjectType: "person", ObjectID: uuid.NewString()})
	for i, e := range written {
		record(t, s, began.Add(time.Duration(i)*time.Second), e)
	}

	read := chain(t, s)
	if len(read) != len(written) {
		t.Fatalf("the trail holds %d entries, want %d", len(read), len(written))
	}
	holds(t, read)
	for i, entry := range read {
		want := written[i]
		if entry.Actor != want.Actor || entry.Action != want.Action || entry.ObjectType != want.ObjectType || entry.ObjectID != want.ObjectID || entry.Project != want.Project {
			t.Errorf("entry %d reads %+v, want %+v", entry.Seq, entry.Entry, want)
		}
		if fmt.Sprint(entry.Detail) != fmt.Sprint(want.Detail) && len(want.Detail) > 0 {
			t.Errorf("entry %d holds the detail %v, want %v", entry.Seq, entry.Detail, want.Detail)
		}
		if at := began.Add(time.Duration(i) * time.Second); !entry.At.Equal(at) {
			t.Errorf("entry %d is of %v, want %v", entry.Seq, entry.At, at)
		}
	}
}

// Go's clock counts nanoseconds and the database microseconds: the hash is of the time the database keeps.
func TestAnEntryIsHashedWithTheTimeTheDatabaseKeeps(t *testing.T) {
	s := dbtest.New(t).Store(t)
	record(t, s, began.Add(789*time.Nanosecond), audit.Entry{Actor: person(), Action: audit.SessionEnded, ObjectType: "person", ObjectID: uuid.NewString()})

	read := chain(t, s)
	holds(t, read)
	if !read[0].At.Equal(began) {
		t.Errorf("the entry is of %v, want %v", read[0].At, began)
	}
}

func TestAppendRefusesWhatAnEntryNeverHolds(t *testing.T) {
	s := dbtest.New(t).Store(t)
	ok := audit.Entry{Actor: person(), Action: audit.MemberRoleChanged, ObjectType: "person", ObjectID: uuid.NewString(), Detail: map[string]any{"from": "none", "to": "viewer"}}
	for _, tc := range []struct {
		name string
		edit func(*audit.Entry)
	}{
		{"an action that is none", func(e *audit.Entry) { e.Action = "member.promoted" }},
		{"a key its action does not list", func(e *audit.Entry) { e.Detail = map[string]any{"note": "a colleague"} }},
		{"a value of another kind than its key's", func(e *audit.Entry) { e.Detail = map[string]any{"from": 3} }},
		{"a value of no kind", func(e *audit.Entry) { e.Detail = map[string]any{"from": nil} }},
		{"a string of 513 characters", func(e *audit.Entry) { e.Detail = map[string]any{"from": strings.Repeat("a", 513)} }},
		{"a number past 2^53", func(e *audit.Entry) {
			e.Action, e.Detail = audit.RulesApplied, map[string]any{"resolved": int64(1)<<53 + 1}
		}},
		{"an actor of no type", func(e *audit.Entry) { e.Actor.Type = "" }},
		{"a person with no id", func(e *audit.Entry) { e.Actor.ID = uuid.Nil }},
		{"a rule with one", func(e *audit.Entry) { e.Actor.Type = audit.Rule }},
		{"nothing it was done to", func(e *audit.Entry) { e.ObjectID = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := ok
			tc.edit(&e)
			err := s.WithOrg(t.Context(), func(q *db.Queries) error { return audit.Append(t.Context(), q, began, e) })
			if err == nil {
				t.Error("it was recorded, want an error")
			}
		})
	}
	if read := chain(t, s); len(read) != 0 {
		t.Errorf("the trail holds %d entries, want none", len(read))
	}
	record(t, s, began, ok)
}

// The chain is one an organization, whatever replica an act runs on: two pools, eight writers and 50 entries each. One writer in
// ten writes its entry and then rolls back, which leaves no gap.
func TestTheChainHoldsUnderConcurrentActs(t *testing.T) {
	const writers, entries = 8, 50
	d := dbtest.New(t)
	replicas := []*store.Store{d.Store(t), d.Store(t)}
	undone := errors.New("the act is undone")

	var all sync.WaitGroup
	for writer := range writers {
		all.Go(func() {
			s := replicas[writer%len(replicas)]
			for i := range entries {
				e := audit.Entry{Actor: person(), Action: audit.DecisionRecorded, ObjectType: "finding", ObjectID: fmt.Sprint(writer, "-", i), Detail: map[string]any{"finding": i}}
				act := func(end error) error {
					return s.WithOrg(t.Context(), func(q *db.Queries) error {
						if err := audit.Append(t.Context(), q, began, e); err != nil {
							return err
						}
						return end
					})
				}
				if (writer*entries+i)%10 == 0 {
					if err := act(undone); !errors.Is(err, undone) {
						t.Errorf("the act that rolls back failed with %v", err)
					}
				}
				if err := act(nil); err != nil {
					t.Errorf("writer %d, entry %d: %v", writer, i, err)
				}
			}
		})
	}
	all.Wait()

	read := chain(t, replicas[0])
	if len(read) != writers*entries {
		t.Fatalf("the trail holds %d entries, want %d", len(read), writers*entries)
	}
	holds(t, read)
}

// The app's role adds to the trail and to its checks, and changes nothing of either.
func TestTheAppCannotChangeAnEntry(t *testing.T) {
	d := dbtest.New(t)
	s := d.Store(t)
	record(t, s, began, audit.Entry{Actor: person(), Action: audit.SessionEnded, ObjectType: "person", ObjectID: uuid.NewString()})
	app := d.Connect(t, d.AppConfig)
	for _, table := range []string{"audit_entries", "audit_checks"} {
		for _, statement := range []string{"update " + table + " set org_id = org_id", "delete from " + table, "truncate " + table} {
			err := pgx.BeginFunc(t.Context(), app, func(tx pgx.Tx) error {
				if _, err := tx.Exec(t.Context(), "select set_config('app.org', $1, true)", s.Org().String()); err != nil {
					return err
				}
				_, err := tx.Exec(t.Context(), statement)
				return err
			})
			if err == nil || !strings.Contains(err.Error(), "permission denied for table "+table) {
				t.Errorf("%q ended with %v, want permission denied", statement, err)
			}
		}
	}
	holds(t, chain(t, s))
}
