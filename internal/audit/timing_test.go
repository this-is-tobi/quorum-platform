//go:build !race

package audit_test

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// Acts of one organization wait for one another for the time of an entry and its commit. This holds that wait where it is
// longest: eight writers that do nothing else.
func TestAuditedActsWithinTheirBoundUnderContention(t *testing.T) {
	const (
		writers = 8
		entries = 50
		bound   = 160 * time.Millisecond
	)
	s := dbtest.New(t).Store(t)
	took := make([]time.Duration, writers*entries)
	var all sync.WaitGroup
	for writer := range writers {
		all.Go(func() {
			for i := range entries {
				e := audit.Entry{Actor: person(), Action: audit.DecisionRecorded, ObjectType: "finding", ObjectID: fmt.Sprint(i), Detail: map[string]any{"finding": i}}
				started := time.Now()
				if err := s.WithOrg(t.Context(), func(q *db.Queries) error { return audit.Append(t.Context(), q, began, e) }); err != nil {
					t.Errorf("writer %d, entry %d: %v", writer, i, err)
				}
				took[writer*entries+i] = time.Since(started)
			}
		})
	}
	all.Wait()

	slices.Sort(took)
	p95 := took[len(took)*95/100-1]
	t.Logf("%d entries by %d writers at once: median %v, p95 %v, slowest %v", len(took), writers, took[len(took)/2], p95, took[len(took)-1])
	if p95 >= bound {
		t.Errorf("the 95th percentile of an entry with %d writers at once is %v, want under %v", writers, p95, bound)
	}
}
