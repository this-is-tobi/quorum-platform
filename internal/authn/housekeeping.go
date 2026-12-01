package authn

import (
	"context"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// HousekeepEvery is how often what has ended is deleted.
const HousekeepEvery = 10 * time.Minute

// Housekeep deletes what has ended: sessions past their absolute end or idle for the
// idle time, logins older than ten minutes, and one-time codes past their end. A
// request never finds one of them alive, so this only keeps the tables small.
func (s *Sessions) Housekeep(ctx context.Context) error {
	now := s.now()
	return s.Store.WithOrg(ctx, func(q *db.Queries) error {
		if _, err := q.DeleteEndedSessions(ctx, db.DeleteEndedSessionsParams{ExpiresAt: now, LastSeenAt: now.Add(-s.Idle)}); err != nil {
			return err
		}
		if _, err := q.DeleteEndedLogins(ctx, now); err != nil {
			return err
		}
		_, err := q.DeleteEndedLocalCodes(ctx, now)
		return err
	})
}

// KeepHouse runs Housekeep every interval until ctx ends, and tells failed of each
// run that failed.
func (s *Sessions) KeepHouse(ctx context.Context, every time.Duration, failed func(error)) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := s.Housekeep(ctx); err != nil && ctx.Err() == nil {
			failed(err)
		}
	}
}
