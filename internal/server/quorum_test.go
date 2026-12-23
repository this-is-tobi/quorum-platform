package server_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

func TestTheStartLogSaysWhichReleasesOfQuorumItReads(t *testing.T) {
	var logs platformtest.LockedBuffer

	platformtest.Start(t, platformtest.LocalConfig(), server.Deps{Logger: platformtest.NewLogger(&logs), Store: dbtest.New(t).Store(t), Console: &platformtest.LockedBuffer{}})

	want := `"line":"quorum: reads results of quorum 0.18.0 to 0.22.x (6 releases held); a newer one is stored, not read, until the platform is updated"`
	if !strings.Contains(logs.String(), want) {
		t.Errorf("the start log lacks %s:\n%s", want, logs.String())
	}
}

func TestTheConfigNamesTheReleasesTheServerReads(t *testing.T) {
	s := platformtest.Start(t, platformtest.LocalConfig(), server.Deps{Store: dbtest.New(t).Store(t), Console: &platformtest.LockedBuffer{}})
	_, port, _ := net.SplitHostPort(s.App)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+s.App+"/v1/config", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "localhost:" + port

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct{ Quorum struct{ First, Last string } }
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}

	if body.Quorum.First != "0.18.0" || body.Quorum.Last != "0.22.0" {
		t.Errorf("quorum = %+v, want 0.18.0 to 0.22.0", body.Quorum)
	}
}

// uploader is a person the platform knows, whose upload the audit trail can name.
func uploader(p *platformtest.Platform) authn.Principal {
	p.T.Helper()
	var person authn.Principal
	p.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&person.ID}, "insert into principals (org_id, issuer, subject) values (app_org(), 'local', 'admin') returning id")
	})
	return person
}

func TestWhatWasStoredUnreadIsReadWhenTheServerStartsHoldingItsRelease(t *testing.T) {
	d := dbtest.New(t)
	st := d.Store(t)
	p := &platformtest.Platform{T: t, DB: d, Store: st}
	p.AddProject("alpha")
	body := newerResult(t)
	// A server that does not hold the release stores a result of 9.0.0 unread.
	outcome, err := ingest.Upload(context.Background(), ingest.Deps{Store: st, Contracts: platformtest.ContractsHolding(t), Limit: 1 << 20}, uploader(p), "alpha", body)
	if err != nil || outcome.Status != ingest.StatusStoredUnread {
		t.Fatalf("Upload = %+v, %v, want the result stored unread", outcome, err)
	}

	// A server updated to hold it reads it, once it has started.
	var logs platformtest.LockedBuffer
	platformtest.Start(t, platformtest.LocalConfig(), server.Deps{
		Logger: platformtest.NewLogger(&logs), Store: st, Console: &platformtest.LockedBuffer{}, Contracts: platformtest.ContractsHolding(t, "9.0.0"),
	})

	platformtest.WaitFor(t, func() bool {
		var status string
		p.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&status}, "select status from runs") })
		return status == "read"
	})
	if want := `quorum: reads results of quorum 0.18.0 to 9.0.x (2 releases held)`; !strings.Contains(logs.String(), want) {
		t.Errorf("the start log lacks %s:\n%s", want, logs.String())
	}
}

func TestWhatWasStoredUnreadIsReadAgainAtEachHousekeepingTick(t *testing.T) {
	d := dbtest.New(t)
	st := d.Store(t)
	p := &platformtest.Platform{T: t, DB: d, Store: st}
	p.AddProject("alpha")
	outcome, err := ingest.Upload(context.Background(), ingest.Deps{Store: st, Contracts: platformtest.ContractsHolding(t), Limit: 1 << 20}, uploader(p), "alpha", newerResult(t))
	if err != nil || outcome.Status != ingest.StatusStoredUnread {
		t.Fatalf("Upload = %+v, %v, want the result stored unread", outcome, err)
	}
	// Its bytes fail their digest when the server starts, so the reading at start cannot read it.
	var digest []byte
	p.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&digest}, "select digest from runs")
		o.Exec("update runs set digest = sha256('other bytes'::bytea)")
	})

	var logs platformtest.LockedBuffer
	platformtest.Start(t, platformtest.LocalConfig(), server.Deps{
		Logger: platformtest.NewLogger(&logs), Store: st, Console: &platformtest.LockedBuffer{},
		Contracts: platformtest.ContractsHolding(t, "9.0.0"), HousekeepEvery: 20 * time.Millisecond,
	})
	platformtest.WaitFor(t, func() bool { return strings.Contains(logs.String(), "a stored result could not be read") })

	// The bytes are whole again, as a run another server stored would be: a later tick reads it.
	p.AsOwner(func(o platformtest.Owner) { o.Exec("update runs set digest = $1", digest) })
	platformtest.WaitFor(t, func() bool {
		var status string
		p.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&status}, "select status from runs") })
		return status == "read"
	})
}

// A submit token that ended more than an hour ago is deleted at a housekeeping tick, and one that ended a minute ago or
// lives is kept: the sweep is called by the server itself, so that a table nobody calls it on does not grow without end.
func TestTheSubmitTokensThatEndedAnHourAgoAreDeletedAtEachHousekeepingTick(t *testing.T) {
	d := dbtest.New(t)
	st := d.Store(t)
	p := &platformtest.Platform{T: t, DB: d, Store: st}
	p.AddProject("alpha")
	p.AsOwner(func(o platformtest.Owner) {
		o.Exec("insert into principals (org_id, issuer, subject) values (app_org(), 'https://idp.example.com', 'ada')")
		for name, ended := range map[string]string{"ended": "2 hours", "recent": "1 minute"} {
			o.Exec(`insert into submit_tokens (org_id, project_id, token_hash, person_id, expires_at)
				select app_org(), projects.id, sha256($1::bytea), principals.id, now() - $2::interval from projects, principals`, name, ended)
		}
	})
	// One connection answers every poll: each AsOwner opens its own, which a test closes at its end.
	owner := d.Connect(t, d.OwnerConfig)
	held := func() (n int) {
		ctx := context.Background()
		tx, err := owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", st.Org().String()); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(ctx, "select count(*) from submit_tokens").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := held(); n != 2 {
		t.Fatalf("the test holds %d submit tokens before the server starts, want 2", n)
	}

	platformtest.Start(t, platformtest.LocalConfig(), server.Deps{
		Logger: platformtest.NewLogger(&platformtest.LockedBuffer{}), Store: st, Console: &platformtest.LockedBuffer{},
		HousekeepEvery: 20 * time.Millisecond,
	})

	platformtest.WaitFor(t, func() bool { return held() == 1 })
	var survivor string
	p.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&survivor}, "select case when token_hash = sha256('recent'::bytea) then 'recent' else 'other' end from submit_tokens")
	})
	if survivor != "recent" {
		t.Errorf("the token that survived the sweep is %q, want the one that ended a minute ago", survivor)
	}
}

// newerResult is a result of the release 9.0.0, whose schemas a test platform stands in for.
func newerResult(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", "newer.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
