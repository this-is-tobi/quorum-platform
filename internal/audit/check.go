package audit

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// CheckEvery is how long a check of the chain is good for: the next is made once it is that old.
const CheckEvery = 24 * time.Hour

// checkPage is how many entries a check holds at once.
const checkPage = 1000

// Why an entry does not hold.
const (
	// Changed is an entry whose hash is not its content's, or not the one an earlier check read.
	Changed = "changed"
	// Unlinked is an entry that does not hold the hash of the one before it.
	Unlinked = "unlinked"
	// Missing is a number no entry has.
	Missing = "missing"
)

// ChainCheck is what a check of the chain found.
type ChainCheck struct {
	At       time.Time `json:"at" doc:"When the chain was read."`
	Entries  int64     `json:"entries" doc:"How many entries hold, from the first: all of them, unless the chain is broken."`
	Holds    bool      `json:"holds" doc:"Whether every entry is what was recorded, as far as the chain can say: it has no key, so whoever owns the database can write one that holds."`
	BrokenAt int64     `json:"brokenAt,omitempty" doc:"The number of the first entry that does not hold. Absent when all do."`
	Why      string    `json:"why,omitempty" enum:"changed,unlinked,missing" doc:"What is wrong there. changed: the entry is not what was recorded. unlinked: it does not follow the entry before it. missing: there is no entry of that number."`
}

// LastCheck is the last check that was made of the organization's chain, by whichever replica, nil before the first.
func LastCheck(ctx context.Context, q *db.Queries) (*ChainCheck, error) {
	row, err := q.LastAuditCheck(ctx)
	if errors.Is(err, store.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading the last check of the audit trail: %w", err)
	}
	check := &ChainCheck{At: row.At.UTC(), Entries: row.LastSeq, Holds: row.Why == nil}
	if row.Why != nil && row.BrokenSeq != nil {
		check.BrokenAt, check.Why = *row.BrokenSeq, *row.Why
	}
	return check, nil
}

// CheckChain reads the chain from its first entry and computes it again, when the last check is a day old at the time now, and
// keeps what it found. One replica checks at a time, and no act waits for it. It returns the last check there is, nil when
// another replica is making the first, and whether it is the one that was made now.
//
// The chain is compared with where the last check that found it whole ended, too: a chain cut short holds by itself, and so
// does one whose hashes were all computed again. Every check that held before that one is covered by it, since an entry's hash
// stands for all the entries before. A check that found the chain broken is no such witness: what it read may be what took the
// place of the entries that are gone.
func CheckChain(ctx context.Context, s *store.Store, now time.Time) (last *ChainCheck, made bool, err error) {
	err = s.WithOrg(ctx, func(q *db.Queries) error {
		mine, err := q.TryAuditCheck(ctx)
		if err != nil {
			return fmt.Errorf("asking whether another replica checks the audit trail: %w", err)
		}
		// Read once the lock is held: the check it waited for is committed by then.
		if last, err = LastCheck(ctx, q); err != nil || !mine || (last != nil && now.Sub(last.At).Abs() < CheckEvery) {
			return err
		}
		started := time.Now()
		found, end, err := walk(ctx, q)
		if err != nil {
			return err
		}
		found.At, found.Holds = store.Timestamp(now).UTC(), found.Why == ""
		keep := db.RecordAuditCheckParams{
			At: found.At, LastSeq: found.Entries, LastHash: end[:], TookMs: int32(min(max(time.Since(started).Milliseconds(), 0), math.MaxInt32)),
		}
		if !found.Holds {
			keep.BrokenSeq, keep.Why = &found.BrokenAt, &found.Why
		}
		if err := q.RecordAuditCheck(ctx, keep); err != nil {
			return fmt.Errorf("keeping the check of the audit trail: %w", err)
		}
		last, made = &found, true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return last, made, nil
}

// walk reads the chain to its end, or to the first entry that does not hold, and returns the hash of the last one that does.
func walk(ctx context.Context, q *db.Queries) (found ChainCheck, end Hash, err error) {
	whole, err := q.LastWholeAuditCheck(ctx)
	if err != nil && !errors.Is(err, store.ErrNoRows) {
		return found, end, fmt.Errorf("reading where the last check of the audit trail ended: %w", err)
	}
	broken := func(at int64, why string) (ChainCheck, Hash, error) {
		found.BrokenAt, found.Why = at, why
		return found, end, nil
	}
	for {
		rows, err := q.ReadAuditChain(ctx, db.ReadAuditChainParams{After: found.Entries, Page: checkPage})
		if err != nil {
			return found, end, fmt.Errorf("reading the audit trail: %w", err)
		}
		for _, row := range rows {
			next := found.Entries + 1
			if row.Seq != next {
				return broken(next, Missing)
			}
			// An entry that does not read as one, or that no hash can be taken of, is none that was recorded.
			entry, err := recorded(row)
			if err != nil {
				return broken(next, Changed)
			}
			if sum, err := entry.Sum(); err != nil || sum != entry.Hash {
				return broken(next, Changed)
			}
			if entry.Prev != end {
				return broken(next, Unlinked)
			}
			if next == whole.LastSeq && entry.Hash != Hash(whole.LastHash) {
				return broken(next, Changed)
			}
			found.Entries, end = next, entry.Hash
		}
		if len(rows) < checkPage {
			break
		}
	}
	if found.Entries < whole.LastSeq {
		return broken(whole.LastSeq, Missing)
	}
	return found, end, nil
}
