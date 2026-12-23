// Package audit is the organization's audit trail: an entry for each act, written in the act's own transaction, so that neither is
// there without the other. The entries make a chain, each holding the hash of its content and of the entry before it, so that a
// change of one, a gap or a swap shows to whoever computes the hashes again. The chain has no key: it bounds the platform, whose
// role can only add to it, and not whoever owns the database (docs/30-security/40-the-audit-trail.md).
package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// Append writes the entry at the end of the organization's chain, in the transaction q belongs to. It is the transaction's last
// statement: from there to the commit the other acts of the organization wait for this one, and since every act waits there last,
// no two wait for each other. The transaction reads what is committed (`store.WithOrg`), so that the entry before is the one of
// the act it waited for. An entry that cannot be written fails the act.
func Append(ctx context.Context, q *db.Queries, at time.Time, e Entry) error {
	if err := e.check(); err != nil {
		return fmt.Errorf("the audit trail: %w", err)
	}
	if err := q.LockAuditChain(ctx); err != nil {
		return fmt.Errorf("waiting for the end of the audit trail: %w", err)
	}
	last, err := q.LastAuditEntry(ctx)
	if err != nil && !errors.Is(err, store.ErrNoRows) {
		return fmt.Errorf("reading the end of the audit trail: %w", err)
	}

	next := Recorded{Entry: e, Seq: last.Seq + 1, At: store.Timestamp(at)}
	copy(next.Prev[:], last.Hash)
	if next.Hash, err = next.Sum(); err != nil {
		return fmt.Errorf("the audit trail: %s: %w", e.Action, err)
	}
	detail, err := detailOf(e.Detail)
	if err != nil {
		return fmt.Errorf("the audit trail: %s: %w", e.Action, err)
	}
	if err := q.AppendAuditEntry(ctx, db.AppendAuditEntryParams{
		Seq: next.Seq, At: next.At, ActorType: e.Actor.Type, ActorID: orNone(e.Actor.ID), Action: string(e.Action),
		ObjectType: e.ObjectType, ObjectID: e.ObjectID, ProjectID: orNone(e.Project),
		Detail: detail, PrevHash: next.Prev[:], Hash: next.Hash[:],
	}); err != nil {
		return fmt.Errorf("writing to the audit trail: %w", err)
	}
	return nil
}

// Read is at most page entries of the chain, in its order, from the one after the number named.
func Read(ctx context.Context, q *db.Queries, after int64, page int32) ([]Recorded, error) {
	rows, err := q.ReadAuditChain(ctx, db.ReadAuditChainParams{After: after, Page: page})
	if err != nil {
		return nil, fmt.Errorf("reading the audit trail: %w", err)
	}
	read := make([]Recorded, len(rows))
	for i, row := range rows {
		if read[i], err = recorded(row); err != nil {
			return nil, err
		}
	}
	return read, nil
}

// recorded is a row of the chain as the entry it is, and an error for one that no append wrote.
func recorded(row db.ReadAuditChainRow) (Recorded, error) {
	detail, err := ReadDetail(row.Detail)
	if err != nil {
		return Recorded{}, fmt.Errorf("the detail of entry %d of the audit trail: %w", row.Seq, err)
	}
	if len(row.PrevHash) != len(Hash{}) || len(row.Hash) != len(Hash{}) {
		return Recorded{}, fmt.Errorf("entry %d of the audit trail holds a hash that is none", row.Seq)
	}
	return Recorded{
		Entry: Entry{
			Actor: Actor{Type: row.ActorType, ID: idOf(row.ActorID)}, Action: Action(row.Action),
			ObjectType: row.ObjectType, ObjectID: row.ObjectID, Project: idOf(row.ProjectID), Detail: detail,
		},
		Seq: row.Seq, At: row.At, Prev: Hash(row.PrevHash), Hash: Hash(row.Hash),
	}, nil
}

func detailOf(detail map[string]any) ([]byte, error) {
	if len(detail) == 0 {
		return []byte("{}"), nil
	}
	return Canonical(detail)
}

// ReadDetail reads what jsonb gives back of a detail, each number whole as it was written.
func ReadDetail(written []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(written))
	decoder.UseNumber()
	var detail map[string]any
	if err := decoder.Decode(&detail); err != nil {
		return nil, err
	}
	return detail, nil
}

func orNone(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func idOf(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}
