package authn_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
)

// ---------------------------------------------------------------------------
// The whole server in the local mode, on the loopback
// ---------------------------------------------------------------------------

// groups is a code as the console prints it: three groups of four characters of
// Crockford's base32, which has no I, L, O or U.
const groups = `[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}`

// consoleLine is the one line the platform prints for a code, with the code in the group.
var consoleLine = regexp.MustCompile(`(?m)^sign in at http://localhost:\d+/sign-in/local with the code (` + groups + `) \(valid 10 minutes, once\)$`)

// wrongCode is a code of the right shape that no printed code is, but for a chance in 2^60.
const wrongCode = "ABCD-EFGH-JKMN"

// localServer is the platform run as serve runs it with no issuer: the server on the
// loopback, its first code printed on a console the test reads, its time the test's.
type localServer struct {
	t       *testing.T
	port    string
	db      *dbtest.DB
	store   *store.Store
	clock   *platformtest.Clock
	console *platformtest.LockedBuffer
	logs    *platformtest.LockedBuffer
}

type localSetup struct{ idle, max time.Duration }

// startLocal runs the platform with no issuer, on the loopback.
func startLocal(t *testing.T, s localSetup) *localServer {
	t.Helper()
	if s.idle == 0 {
		s.idle = time.Hour
	}
	if s.max == 0 {
		s.max = 12 * time.Hour
	}
	l := &localServer{t: t, clock: platformtest.NewClock(time.Now()), console: &platformtest.LockedBuffer{}, logs: &platformtest.LockedBuffer{}}
	l.db = dbtest.New(t)
	l.store = l.db.Store(t)
	running := platformtest.Start(t, config.Config{Role: "api", SessionIdle: s.idle, SessionMax: s.max}, server.Deps{
		Logger: platformtest.NewLogger(l.logs), Store: l.store, Console: l.console, Clock: l.clock.Now,
	})
	var err error
	if _, l.port, err = net.SplitHostPort(running.App); err != nil {
		t.Fatal(err)
	}
	return l
}

// send makes a request as the platform's own page does: a request that changes
// something carries the custom header. host, when set, is the Host the request names.
func (l *localServer) send(method, path, host, body string, cookies ...*http.Cookie) answer {
	l.t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, "http://127.0.0.1:"+l.port+path, reader)
	if err != nil {
		l.t.Fatal(err)
	}
	if method != http.MethodGet {
		req.Header.Set("X-Quorum-Platform", "1")
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if host != "" {
		req.Host = host
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		l.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		l.t.Fatal(err)
	}
	return answer{status: resp.StatusCode, header: resp.Header, body: string(raw)}
}

func (l *localServer) get(path string, cookies ...*http.Cookie) answer {
	l.t.Helper()
	return l.send(http.MethodGet, path, "", "", cookies...)
}

// signIn types the code on the sign-in page, in a browser that holds the cookies given.
func (l *localServer) signIn(code string, cookies ...*http.Cookie) answer {
	l.t.Helper()
	body, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		l.t.Fatal(err)
	}
	return l.send(http.MethodPost, "/auth/local", "", string(body), cookies...)
}

func (l *localServer) askForACode() answer {
	l.t.Helper()
	return l.send(http.MethodPost, "/auth/local/code", "", "")
}

// signedIn signs the local admin in with the newest code and returns the session's cookie.
func (l *localServer) signedIn() *http.Cookie {
	l.t.Helper()
	a := l.signIn(l.code())
	cookie := a.cookie(authn.LocalCookieName)
	if a.status != http.StatusNoContent || cookie == nil {
		l.t.Fatalf("the sign-in answered %d %q with the cookie %v, want 204 and a session", a.status, a.body, cookie)
	}
	return &http.Cookie{Name: cookie.Name, Value: cookie.Value}
}

// printed is every code the console shows, in the order it showed them.
func (l *localServer) printed() []string {
	var codes []string
	for _, m := range consoleLine.FindAllStringSubmatch(l.console.String(), -1) {
		codes = append(codes, m[1])
	}
	return codes
}

// code is the newest code on the console.
func (l *localServer) code() string {
	l.t.Helper()
	codes := l.printed()
	if len(codes) == 0 {
		l.t.Fatalf("the console shows no code:\n%s", l.console.String())
	}
	return codes[len(codes)-1]
}

// codeRow is a row of the table of codes, as its owner reads it.
type codeRow struct {
	hash       []byte
	tries      int
	used       bool
	expiresAt  time.Time
	hashAsText string
}

// codeRows reads the table of codes behind the platform's back, oldest first.
func codeRows(t *testing.T, d *dbtest.DB, s *store.Store) []codeRow {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Connect(t, d.OwnerConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", s.Org().String()); err != nil {
		t.Fatal(err)
	}
	rows, err := tx.Query(ctx, "select code_hash, tries, used_at is not null, expires_at, encode(code_hash, 'escape') from local_codes order by created_at, code_hash")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var found []codeRow
	for rows.Next() {
		var r codeRow
		if err := rows.Scan(&r.hash, &r.tries, &r.used, &r.expiresAt, &r.hashAsText); err != nil {
			t.Fatal(err)
		}
		found = append(found, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return found
}

func (l *localServer) codeRows() []codeRow { return codeRows(l.t, l.db, l.store) }

// count is how many rows a query of the owner's counts, the organization bound.
func (l *localServer) count(query string, args ...any) int {
	l.t.Helper()
	ctx := context.Background()
	tx, err := l.db.Connect(l.t, l.db.OwnerConfig).Begin(ctx)
	if err != nil {
		l.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", l.store.Org().String()); err != nil {
		l.t.Fatal(err)
	}
	var n int
	if err := tx.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		l.t.Fatal(err)
	}
	return n
}

// titleOf is the title of the problem the answer holds.
func titleOf(a answer) string {
	var p struct{ Title string }
	_ = json.Unmarshal([]byte(a.body), &p)
	return p.Title
}

func compact(code string) string { return strings.ReplaceAll(code, "-", "") }

const (
	invalidTitle = "That code is not valid: it may be used, expired or mistyped."
	tooSoonTitle = "A new code was printed less than a minute ago."
)

// refusedAsInvalid says whether the answer is the one a code that does not sign anyone in gets.
func refusedAsInvalid(a answer) bool {
	return a.status == http.StatusUnauthorized && a.problemCode() == "auth.code-invalid" && titleOf(a) == invalidTitle &&
		a.cookie(authn.LocalCookieName) == nil
}
