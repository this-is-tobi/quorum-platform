package server_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

func TestTheWaitIsSaidOnceAndThenAtTimes(t *testing.T) {
	d := dbtest.New(t)
	cfg := platformtest.LocalConfig()
	cfg.DatabaseWait = time.Minute
	var tries atomic.Int64
	var logs platformtest.LockedBuffer
	var opened atomic.Pointer[store.Store]
	// The last cleanup is the first asked for: the server has stopped when this one runs.
	t.Cleanup(func() {
		if err := opened.Load().WithOrgRead(context.Background(), func(*db.Queries) error { return nil }); err == nil {
			t.Error("the database the server opened is still open after it stopped")
		}
	})

	s := platformtest.Start(t, cfg, server.Deps{
		Logger: platformtest.NewLogger(&logs), Console: &bytes.Buffer{}, OpenEvery: 10 * time.Millisecond,
		Open: func(ctx context.Context) (*store.Store, error) {
			if tries.Add(1) <= 25 {
				return nil, fmt.Errorf("%w: nothing listens there", store.ErrNoAnswer)
			}
			database, err := store.Open(ctx, d.AppConfig)
			opened.Store(database)
			return database, err
		},
	})
	platformtest.WaitFor(t, func() bool {
		status, _, _ := tryGet("http://" + s.Internal + "/readyz")
		return status == http.StatusOK
	})

	// 25 tries at 10 ms are a quarter of a second at least, and it is said at the first and then every ten tries' time.
	said := strings.Count(logs.String(), `"msg":"waiting for the database"`)
	if said < 2 || said > 15 {
		t.Errorf("the wait is said %d times in 25 tries, want at the first and then every tenth's time", said)
	}
	if !strings.Contains(logs.String(), "nothing listens there") {
		t.Errorf("the log does not say what the tries were told:\n%s", logs.String())
	}
}

// held is a console whose first line is written once the test lets it: the local sign-in's code is printed after the database is there
// and before the app's port serves.
type held struct{ until chan struct{} }

func (h held) Write(p []byte) (int, error) {
	<-h.until
	return len(p), nil
}

func TestAPlatformThatWaitedIsNotReadyBeforeItServes(t *testing.T) {
	d := dbtest.New(t)
	cfg := platformtest.LocalConfig()
	cfg.DatabaseWait = time.Minute
	console := held{until: make(chan struct{})}
	var tries atomic.Int64
	var logs platformtest.LockedBuffer

	s := platformtest.Start(t, cfg, server.Deps{
		Logger: platformtest.NewLogger(&logs), Console: console, OpenEvery: 10 * time.Millisecond,
		Open: func(ctx context.Context) (*store.Store, error) {
			if tries.Add(1) == 1 {
				return nil, store.ErrNoAnswer
			}
			return store.Open(ctx, d.AppConfig)
		},
	})
	platformtest.WaitFor(t, func() bool { return strings.Contains(logs.String(), `"line":"database: PostgreSQL `) })

	if status, body := get(t, "http://"+s.Internal+"/readyz"); status != http.StatusServiceUnavailable || body != "not ready: the platform is starting" {
		t.Errorf("/readyz answers %d %q with the database there and the app's port not served, want 503 and that the platform is starting", status, body)
	}
	close(console.until)
	platformtest.WaitFor(t, func() bool {
		status, _, _ := tryGet("http://" + s.Internal + "/readyz")
		return status == http.StatusOK
	})
}
