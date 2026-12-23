package audit_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const day = 24 * time.Hour

// chained is a chain, with what a test does to it as the owner of its tables, which the platform is not.
type chained struct {
	*platformtest.Platform
	t *testing.T
}

func newChain(t *testing.T, entries int) chained {
	t.Helper()
	d := dbtest.New(t)
	c := chained{Platform: &platformtest.Platform{T: t, DB: d, Store: d.Store(t)}, t: t}
	c.add(entries)
	return c
}

// add records entries in one transaction, each by the append every act makes.
func (c chained) add(entries int) {
	c.t.Helper()
	ctx := c.t.Context()
	err := c.Store.WithOrg(ctx, func(q *db.Queries) error {
		for i := range entries {
			e := audit.Entry{Actor: person(), Action: audit.TeamCreated, ObjectType: audit.ObjectTeam, ObjectID: uuid.NewString(), Detail: map[string]any{"team": "payments"}}
			if err := audit.Append(ctx, q, began.Add(time.Duration(i)*time.Second), e); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.t.Fatal(err)
	}
}

func (c chained) owner(sql string, args ...any) {
	c.t.Helper()
	c.AsOwner(func(o platformtest.Owner) { o.Exec(sql, args...) })
}

// check makes the check due at a time, and fails the test when none was made.
func (c chained) check(at time.Time) audit.ChainCheck {
	c.t.Helper()
	found, made, err := audit.CheckChain(c.t.Context(), c.Store, at)
	if err != nil || !made {
		c.t.Fatalf("the check of %v was made: %v, %v", at, made, err)
	}
	return *found
}

// rehash gives the entries from a number to another the hashes of what they now hold, each following the one before: what
// whoever owns the database can do, since the chain has no key.
func (c chained) rehash(from, to int64) {
	c.t.Helper()
	read := chain(c.t, c.Store)
	c.AsOwner(func(o platformtest.Owner) {
		for i := from; i <= to; i++ {
			e := &read[i-1]
			if i > from {
				e.Prev = read[i-2].Hash
			}
			sum, err := e.Sum()
			if err != nil {
				c.t.Fatal(err)
			}
			e.Hash = sum
			o.Exec("update audit_entries set prev_hash = $2, hash = $3 where seq = $1", i, e.Prev[:], e.Hash[:])
		}
	})
}

func (c chained) wants(name string, got audit.ChainCheck, brokenAt int64, why string) {
	c.t.Helper()
	if got.Holds != (why == "") || got.BrokenAt != brokenAt || got.Why != why {
		c.t.Errorf("%s: the check found %+v, want the entry %d %q", name, got, brokenAt, why)
	}
}

func TestAChainNobodyTouchedHolds(t *testing.T) {
	c := newChain(t, 0)
	if got := c.check(began); !got.Holds || got.Entries != 0 || !got.At.Equal(began) {
		t.Errorf("an empty chain: %+v, want it to hold at %v", got, began)
	}

	c.add(10)
	got := c.check(began.Add(day))
	c.wants("ten entries", got, 0, "")
	if got.Entries != 10 {
		t.Errorf("the check read %d entries, want 10", got.Entries)
	}
}

// Each way of altering the chain, by whoever writes to its table and does or does not compute the hashes again, is found at the
// first entry that no longer holds.
func TestEachWayOfAlteringTheChainIsFound(t *testing.T) {
	const change = `update audit_entries set detail = '{"team": "platform"}' where seq = $1`
	for _, tc := range []struct {
		name     string
		alter    func(c chained)
		brokenAt int64
		why      string
	}{
		{"what an entry says", func(c chained) { c.owner(change, 5) }, 5, "changed"},
		{"who acted", func(c chained) { c.owner("update audit_entries set actor_id = gen_random_uuid() where seq = 5") }, 5, "changed"},
		{"when, by a microsecond", func(c chained) { c.owner("update audit_entries set at = at + interval '1 microsecond' where seq = 5") }, 5, "changed"},
		{"on which project", func(c chained) { c.owner("update audit_entries set project_id = gen_random_uuid() where seq = 5") }, 5, "changed"},
		{"an entry whose detail is no object", func(c chained) { c.owner("update audit_entries set detail = '[1]' where seq = 5") }, 5, "changed"},
		{"an entry whose detail holds a fraction", func(c chained) { c.owner(`update audit_entries set detail = '{"team": 1.5}' where seq = 5`) }, 5, "changed"},
		{"an entry with its hash computed again", func(c chained) { c.owner(change, 5); c.rehash(5, 5) }, 6, "unlinked"},
		{"an entry with every hash after it computed again", func(c chained) { c.owner(change, 5); c.rehash(5, 10) }, 10, "changed"},
		{"the last entry, with its hash computed again", func(c chained) { c.owner(change, 10); c.rehash(10, 10) }, 10, "changed"},
		{"an entry deleted", func(c chained) { c.owner("delete from audit_entries where seq = 5") }, 5, "missing"},
		{"the first entries deleted", func(c chained) { c.owner("delete from audit_entries where seq < 4") }, 1, "missing"},
		{"the last entries deleted", func(c chained) { c.owner("delete from audit_entries where seq > 7") }, 10, "missing"},
		{"every entry deleted", func(c chained) { c.owner("delete from audit_entries") }, 10, "missing"},
		{"two entries that took each other's place", func(c chained) {
			c.owner("update audit_entries set seq = 1000 where seq = 5")
			c.owner("update audit_entries set seq = 5 where seq = 6")
			c.owner("update audit_entries set seq = 6 where seq = 1000")
		}, 5, "changed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newChain(t, 10)
			c.wants("before", c.check(began), 0, "")

			tc.alter(c)

			c.wants("after", c.check(began.Add(day)), tc.brokenAt, tc.why)
			// A broken chain takes the acts that follow: refusing them would let whoever broke it stop the platform.
			c.add(1)
		})
	}
}

// A chain cut short holds by itself, so what says it is the last check that found it whole: whatever the checks after it read, and
// however many entries fill the numbers since.
func TestACutTailIsSaidUntilItIsPutBack(t *testing.T) {
	c := newChain(t, 50)
	c.wants("before", c.check(began), 0, "")
	c.owner("create table kept as select * from audit_entries where seq > 40")
	c.owner("delete from audit_entries where seq > 40")

	for i := 1; i <= 3; i++ {
		got := c.check(began.Add(time.Duration(i) * day))
		c.wants("cut", got, 50, "missing")
		if got.Entries != 40 {
			t.Errorf("the check read %d entries that hold, want the 40 left", got.Entries)
		}
	}

	c.add(4)
	c.wants("cut, with acts since", c.check(began.Add(4*day)), 50, "missing")
	c.add(6)
	c.wants("cut, with as many acts since", c.check(began.Add(5*day)), 50, "changed")
	c.add(5)
	c.wants("cut, with more acts since", c.check(began.Add(6*day)), 50, "changed")

	c.owner("delete from audit_entries where seq > 40")
	c.owner("insert into audit_entries select * from kept")
	c.wants("put back", c.check(began.Add(7*day)), 0, "")
}

func TestOneReplicaChecksADay(t *testing.T) {
	c := newChain(t, 10)
	stores := []*store.Store{c.Store, c.DB.Store(t)}
	checks := func(at time.Time) (made int) {
		t.Helper()
		var all sync.WaitGroup
		done := make([]bool, len(stores))
		for i, s := range stores {
			all.Go(func() {
				var err error
				if _, done[i], err = audit.CheckChain(t.Context(), s, at); err != nil {
					t.Error(err)
				}
			})
		}
		all.Wait()
		for _, one := range done {
			if one {
				made++
			}
		}
		return made
	}

	for _, tc := range []struct {
		after time.Duration
		want  int
	}{{0, 1}, {time.Minute, 0}, {day - time.Second, 0}, {day, 1}, {day + time.Hour, 0}, {2 * day, 1}} {
		if got := checks(began.Add(tc.after)); got != tc.want {
			t.Errorf("%v after the first check, %d of the two replicas checked the chain, want %d", tc.after, got, tc.want)
		}
	}

	// The replica that made none reads what the other found.
	found, made, err := audit.CheckChain(t.Context(), stores[1], began.Add(2*day+time.Hour))
	if err != nil || made || !found.Holds || found.Entries != 10 || !found.At.Equal(began.Add(2*day)) {
		t.Errorf("a replica with no check to make read %+v, %v, %v, want the last check", found, made, err)
	}
}

// A clock that was wrong when a check was kept does not put the next one off for as long.
func TestACheckKeptInTheFutureDoesNotStopTheNext(t *testing.T) {
	c := newChain(t, 3)
	c.check(began.Add(365 * day))
	c.check(began)
}

func TestTheCheckReadsInPages(t *testing.T) {
	c := newChain(t, 2500)
	if got := c.check(began); !got.Holds || got.Entries != 2500 {
		t.Fatalf("the check found %+v, want 2,500 entries that hold", got)
	}
	// The first entry of the second page and the last of all, each deleted alone.
	c.owner("delete from audit_entries where seq = 2500")
	c.wants("the last entry deleted", c.check(began.Add(day)), 2500, "missing")
	c.owner("delete from audit_entries where seq = 1001")
	c.wants("the first entry of a page deleted", c.check(began.Add(2*day)), 1001, "missing")
}

// The check and the acts wait for nothing of each other: the lock that keeps two replicas from checking at once is not the one
// that orders the entries.
func TestTheCheckHoldsNoLockThatAnActWaitsFor(t *testing.T) {
	c := newChain(t, 5)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	e := audit.Entry{Actor: person(), Action: audit.SessionEnded, ObjectType: audit.ObjectPerson, ObjectID: uuid.NewString()}

	err := c.Store.WithOrg(ctx, func(q *db.Queries) error {
		if err := audit.Append(ctx, q, began, e); err != nil {
			return err
		}
		// The act has not committed yet, and holds the end of the chain.
		found, made, err := audit.CheckChain(ctx, c.Store, began)
		if err != nil || !made || found.Entries != 5 {
			t.Errorf("a check during an act: %+v, %v, %v, want it made over the 5 entries committed", found, made, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = c.Store.WithOrg(ctx, func(q *db.Queries) error {
		if mine, err := q.TryAuditCheck(ctx); err != nil || !mine {
			t.Fatalf("holding the check's lock: %v, %v", mine, err)
		}
		if _, made, err := audit.CheckChain(ctx, c.DB.Store(t), began.Add(day)); err != nil || made {
			t.Errorf("a second check at once was made: %v, %v", made, err)
		}
		return c.Store.WithOrg(ctx, func(q *db.Queries) error { return audit.Append(ctx, q, began, e) })
	})
	if err != nil {
		t.Errorf("an act during a check: %v", err)
	}
}

func TestAnUncheckedChainIsSaidSo(t *testing.T) {
	c := newChain(t, 1)
	read := func() (check *audit.ChainCheck) {
		t.Helper()
		err := c.Store.WithOrgRead(t.Context(), func(q *db.Queries) error {
			var err error
			check, err = audit.LastCheck(t.Context(), q)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return check
	}

	if got := read(); got != nil {
		t.Errorf("before the first check, the last one is %+v, want none", got)
	}
	c.check(began)
	got := read()
	if got == nil || !got.Holds || got.Entries != 1 {
		t.Fatalf("the last check is %+v, want the one just made", got)
	}
	// A chain that holds says nothing of a break.
	written, err := json.Marshal(got)
	if err != nil || strings.Contains(string(written), "broken") || strings.Contains(string(written), "why") {
		t.Errorf("the check is written %s, %v", written, err)
	}
}
