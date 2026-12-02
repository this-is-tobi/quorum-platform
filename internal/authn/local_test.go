package authn_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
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
	cfg     config.Config
	db      *dbtest.DB
	store   *store.Store
	clock   *clock
	console *lockedBuffer
	logs    *lockedBuffer
}

type localSetup struct{ idle, max time.Duration }

func listenOnLoopback(t *testing.T) net.Listener {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

func startLocal(t *testing.T, s localSetup) *localServer {
	t.Helper()
	if s.idle == 0 {
		s.idle = time.Hour
	}
	if s.max == 0 {
		s.max = 12 * time.Hour
	}
	appLn, internalLn := listenOnLoopback(t), listenOnLoopback(t)
	_, port, err := net.SplitHostPort(appLn.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	l := &localServer{t: t, port: port, clock: &clock{now: time.Now()}, console: &lockedBuffer{}, logs: &lockedBuffer{}}
	l.cfg = config.Config{
		Listen: appLn.Addr().String(), InternalListen: internalLn.Addr().String(),
		PublicURL: &url.URL{Scheme: "http", Host: "localhost:" + port}, Role: "api",
		SessionIdle: s.idle, SessionMax: s.max, CSPReportOnly: true,
	}
	l.db = dbtest.New(t)
	l.store = l.db.Store(t)

	logger := slog.New(slog.NewJSONHandler(l.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- server.Run(ctx, l.cfg, server.Deps{
			Logger: logger, Store: l.store, Console: l.console, Clock: l.clock.Now,
			AppListener: appLn, InternalListener: internalLn, DrainDelay: time.Millisecond,
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("the server stopped with %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("the server did not stop within 10 seconds of its context ending")
		}
	})
	deadline := time.Now().Add(10 * time.Second)
	for !alive("http://" + l.cfg.InternalListen + "/livez") {
		if time.Now().After(deadline) {
			t.Fatal("the server did not answer its probe within 10 seconds")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return l
}

// alive says whether a probe answers 200.
func alive(probe string) bool {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, probe, nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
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

func (l *localServer) signIn(code string) answer {
	l.t.Helper()
	body, err := json.Marshal(map[string]string{"code": code})
	if err != nil {
		l.t.Fatal(err)
	}
	return l.send(http.MethodPost, "/auth/local", "", string(body))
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

// ---------------------------------------------------------------------------
// When the local mode may run
// ---------------------------------------------------------------------------

func TestTheLocalModeNeedsALoopbackAddressOrComposesWord(t *testing.T) {
	const refusal = "QUORUM_PLATFORM_OIDC_ISSUER: is unset, and the platform listens on 0.0.0.0:8080, which is no loopback address: " +
		"set an OIDC issuer, or listen on 127.0.0.1 (in a container whose port is published on the host's 127.0.0.1 alone, " +
		"set QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK=true)"

	cases := []struct {
		name    string
		env     map[string]string
		refused bool
	}{
		{"127.0.0.1", map[string]string{"QUORUM_PLATFORM_LISTEN": "127.0.0.1:8080"}, false},
		{"[::1]", map[string]string{"QUORUM_PLATFORM_LISTEN": "[::1]:8080"}, false},
		{"localhost", map[string]string{"QUORUM_PLATFORM_LISTEN": "localhost:8080"}, false},
		{"0.0.0.0 is refused with Decision 23's words", map[string]string{
			"QUORUM_PLATFORM_LISTEN": "0.0.0.0:8080", "QUORUM_PLATFORM_PUBLIC_URL": "http://localhost:8080",
		}, true},
		{"0.0.0.0 in a container whose port is published on the loopback", map[string]string{
			"QUORUM_PLATFORM_LISTEN": "0.0.0.0:8080", "QUORUM_PLATFORM_PUBLIC_URL": "http://localhost:8080",
			"QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK": "true",
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, problems := config.Load(func(name string) (string, bool) {
				value, set := tc.env[name]
				return value, set
			}, config.CheckFile, config.ReadFile)

			if cfg.OIDC != nil {
				t.Fatalf("OIDC is %+v, want nil: no issuer is set, so this is the local mode", cfg.OIDC)
			}
			var lines []string
			for _, p := range problems {
				lines = append(lines, p.String())
			}
			switch {
			case tc.refused && (len(lines) != 1 || lines[0] != refusal):
				t.Errorf("problems %q, want exactly %q", lines, refusal)
			case !tc.refused && len(lines) != 0:
				t.Errorf("problems %q, want none", lines)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// The code
// ---------------------------------------------------------------------------

func TestTheCodeIsPrintedOnTheConsoleAndNeverInTheLog(t *testing.T) {
	t.Run("one line, as Decision 23 words it", func(t *testing.T) {
		var console lockedBuffer
		local := authn.NewLocal(dbtest.New(t).Store(t), &console, &url.URL{Scheme: "http", Host: "localhost:8080"})
		if err := local.PrintCode(context.Background()); err != nil {
			t.Fatal(err)
		}

		line := regexp.MustCompile(`^sign in at http://localhost:8080/sign-in/local with the code ` + groups + ` \(valid 10 minutes, once\)\n$`)
		if !line.MatchString(console.String()) {
			t.Errorf("the console holds %q, want one line of the form %s", console.String(), line)
		}
	})

	t.Run("the server prints one at start, and the log holds no code of any it printed", func(t *testing.T) {
		l := startLocal(t, localSetup{})
		if got := l.printed(); len(got) != 1 || strings.Count(l.console.String(), "\n") != 1 {
			t.Fatalf("the console holds %q, want one line with one code", l.console.String())
		}

		// A sign-in, who is signed in, a wrong try, another code and its sign-in.
		cookie := l.signedIn()
		l.get("/v1/me", cookie)
		l.signIn(wrongCode)
		l.clock.Advance(2 * time.Minute)
		if a := l.askForACode(); a.status != http.StatusNoContent {
			t.Fatalf("asking for a code answered %d %q, want 204", a.status, a.body)
		}
		l.signIn(l.code())

		codes := l.printed()
		if len(codes) != 2 {
			t.Fatalf("the console shows %d codes, want 2", len(codes))
		}
		log := l.logs.String()
		if !strings.Contains(log, `"route":"POST /auth/local"`) {
			t.Fatalf("the log has no request line of the sign-in, so it was not captured:\n%s", log)
		}
		for _, code := range append(codes, wrongCode) {
			for _, spelled := range []string{code, compact(code), strings.ToLower(code)} {
				if strings.Contains(log, spelled) {
					t.Errorf("the log holds the code %q", spelled)
				}
			}
		}
		if strings.Contains(log, "sign in at") {
			t.Errorf("the log holds the console's line:\n%s", log)
		}
	})
}

func TestACodeSignsTheLocalAdminInOnce(t *testing.T) {
	l := startLocal(t, localSetup{})
	code := l.code()

	a := l.signIn(code)
	cookie := a.cookie(authn.LocalCookieName)
	if a.status != http.StatusNoContent || cookie == nil || a.body != "" {
		t.Fatalf("the code answered %d %q with the cookie %v, want 204, no body and a session", a.status, a.body, cookie)
	}

	me := l.get("/v1/me", &http.Cookie{Name: cookie.Name, Value: cookie.Value})
	var who struct {
		Name, IssuerHost, Subject, Mode, Role string
		Permissions                           []string
	}
	if err := json.Unmarshal([]byte(me.body), &who); err != nil || me.status != http.StatusOK {
		t.Fatalf("GET /v1/me answered %d %q", me.status, me.body)
	}
	if who.Name != "Local admin" || who.Subject != "admin" || who.Mode != "local" || who.Role != "admin" || who.IssuerHost != "" {
		t.Errorf("signed in as %+v, want the local admin: subject admin, mode local, role admin, no issuer host", who)
	}
	if len(who.Permissions) == 0 {
		t.Error("the local admin holds no permission, though the role is admin")
	}
	if n := l.count("select count(*) from principals where issuer = 'local' and subject = 'admin' and name = 'Local admin'"); n != 1 {
		t.Errorf("%d principals of issuer local and subject admin, want 1", n)
	}

	if again := l.signIn(code); !refusedAsInvalid(again) {
		t.Errorf("the second use of the code answered %d %q, want 401 auth.code-invalid and no session", again.status, again.body)
	}
	if n := l.count("select count(*) from sessions"); n != 1 {
		t.Errorf("%d sessions, want the one the code began", n)
	}
}

func TestTheLocalAdminIsTheOneAdminAndStays(t *testing.T) {
	l := startLocal(t, localSetup{})
	cookie := l.signedIn()

	list := l.get("/v1/admin/members", cookie)
	var members []struct{ ID, Name, Subject, Role string }
	if err := json.Unmarshal([]byte(list.body), &members); err != nil || list.status != http.StatusOK {
		t.Fatalf("GET /v1/admin/members answered %d %q", list.status, list.body)
	}
	if len(members) != 1 || members[0].Name != "Local admin" || members[0].Role != "admin" {
		t.Fatalf("members %+v, want the local admin, the one admin", members)
	}

	lowered := l.send(http.MethodPut, "/v1/admin/members/"+members[0].ID, "", `{"role":"viewer"}`, cookie)
	if lowered.status != http.StatusConflict || lowered.problemCode() != "member.last-admin" {
		t.Errorf("lowering the one admin answered %d %q, want 409 member.last-admin", lowered.status, lowered.body)
	}
}

// seedOIDCAdmin is a person who signed in through an issuer, in the database the local mode
// is then pointed at, and holds the admin role there.
func seedOIDCAdmin(t *testing.T, d *dbtest.DB, s *store.Store) {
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
	var id string
	if err := tx.QueryRow(ctx, "insert into principals (org_id, issuer, subject, name) values (app_org(), 'https://keycloak.example.com/realms/example', 'grace', 'Grace') returning id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "insert into memberships (org_id, subject_id, relation, object_type, object_id) values (app_org(), $1, 'admin', 'organization', app_org())", id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

// A database that was used under an issuer and is then pointed at the local mode has an
// admin already, one no one can sign in as now. The local admin is the one who can, so it
// holds the admin role at every local sign-in (PF51), and the admin of the issuer is no admin
// the organization keeps (PF52).
func TestTheLocalAdminHoldsTheAdminRoleWhereAnAdminOfAnIssuerExists(t *testing.T) {
	// startLocal makes its own database, so the seed goes in beside the running server,
	// before the first sign-in reads who is an admin.
	l := startLocal(t, localSetup{})
	seedOIDCAdmin(t, l.db, l.store)

	cookie := l.signedIn()
	me := l.get("/v1/me", cookie)
	var who struct{ Role string }
	if err := json.Unmarshal([]byte(me.body), &who); err != nil || me.status != http.StatusOK || who.Role != "admin" {
		t.Fatalf("GET /v1/me answered %d %q, want the local admin with the admin role", me.status, me.body)
	}
	list := l.get("/v1/admin/members", cookie)
	var members []struct{ ID, Name, Subject, Role string }
	if err := json.Unmarshal([]byte(list.body), &members); err != nil || list.status != http.StatusOK || len(members) != 2 {
		t.Fatalf("GET /v1/admin/members answered %d %q, want the local admin, who may read it, and the issuer's admin", list.status, list.body)
	}
	var local, issuer string
	for _, m := range members {
		if m.Subject == "admin" {
			local = m.ID
		} else {
			issuer = m.ID
		}
	}

	// The organization keeps the admin who can sign in: the local admin cannot step down
	// because an admin of an issuer is on the list, and the issuer's admin may be lowered.
	if a := l.send(http.MethodPut, "/v1/admin/members/"+local, "", `{"role":"viewer"}`, cookie); a.status != http.StatusConflict || a.problemCode() != "member.last-admin" {
		t.Errorf("lowering the local admin beside an admin of an issuer answered %d %q, want 409 member.last-admin", a.status, a.body)
	}
	if a := l.send(http.MethodPut, "/v1/admin/members/"+issuer, "", `{"role":"viewer"}`, cookie); a.status != http.StatusOK {
		t.Errorf("lowering an admin no one can sign in as answered %d %q, want 200", a.status, a.body)
	}

	// A role taken away behind the platform's back is given again at the next sign-in.
	ctx := context.Background()
	tx, err := l.db.Connect(t, l.db.OwnerConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", l.store.Org().String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "update memberships set relation = 'viewer' where subject_id = $1", local); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	l.clock.Advance(2 * time.Minute)
	if a := l.askForACode(); a.status != http.StatusNoContent {
		t.Fatalf("asking for a code answered %d %q", a.status, a.body)
	}
	again := l.signedIn()
	if a := l.get("/v1/me", again); !strings.Contains(a.body, `"role":"admin"`) {
		t.Errorf("after another sign-in /v1/me answered %q, want the admin role given again", a.body)
	}
}

func TestACodeIsKeptAsItsHashAndNothingElse(t *testing.T) {
	l := startLocal(t, localSetup{})
	code := l.code()

	rows := l.codeRows()
	if len(rows) != 1 {
		t.Fatalf("%d rows of codes, want the one printed", len(rows))
	}
	want := sha256.Sum256([]byte(compact(code)))
	if !bytes.Equal(rows[0].hash, want[:]) {
		t.Errorf("the row holds %x, want the SHA-256 of the code, %x", rows[0].hash, want)
	}
	for _, spelled := range []string{code, compact(code)} {
		if strings.Contains(rows[0].hashAsText, spelled) || bytes.Contains(rows[0].hash, []byte(spelled)) {
			t.Errorf("the row holds the code %q in clear", spelled)
		}
	}
}

func TestACodeIsReadInCrockfordsForgivingSpelling(t *testing.T) {
	text := string(rune(0x039D)) // a Greek capital nu, which draws as an N
	for _, tc := range []struct {
		name, typed, want string
		ok                bool
	}{
		{"as printed", "ABCD-EFGH-JKMN", "ABCDEFGHJKMN", true},
		{"in lower case", "abcd-efgh-jkmn", "ABCDEFGHJKMN", true},
		{"with no dashes", "ABCDEFGHJKMN", "ABCDEFGHJKMN", true},
		{"with spaces for dashes", "ABCD EFGH JKMN", "ABCDEFGHJKMN", true},
		{"with white space around it", "  ABCD-EFGH-JKMN\n", "ABCDEFGHJKMN", true},
		{"with O read as zero", "OOoo-0000-0000", "000000000000", true},
		{"with I and L read as one", "IiLl-1111-1111", "111111111111", true},
		{"with a U, which is no symbol", "ABCD-EFGH-JKMU", "", false},
		{"too short", "ABCD-EFGH", "", false},
		{"too long", "ABCD-EFGH-JKMN-PQRS", "", false},
		{"empty", "", "", false},
		{"with a character outside the alphabet", "ABCD-EFGH-JKM!", "", false},
		{"with a letter that only looks like one", "ABCD-EFGH-JKM" + text, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := authn.NormalizeCode(tc.typed)
			if ok != tc.ok || got != tc.want {
				t.Errorf("NormalizeCode(%q) = %q, %v, want %q, %v", tc.typed, got, ok, tc.want, tc.ok)
			}
		})
	}

	l := startLocal(t, localSetup{})
	typed := strings.ToLower(compact(l.code()))
	if a := l.signIn(typed); a.status != http.StatusNoContent {
		t.Errorf("the code typed in lower case with no dashes answered %d %q, want 204", a.status, a.body)
	}
}

func TestEveryCodeIsTwelveCrockfordCharactersFromAllOfTheAlphabet(t *testing.T) {
	var console lockedBuffer
	clk := &clock{now: time.Now()}
	local := authn.NewLocal(dbtest.New(t).Store(t), &console, &url.URL{Scheme: "http", Host: "localhost:8080"})
	local.Sessions().Clock = clk.Now

	const printed = 320
	for range printed {
		if err := local.PrintCode(context.Background()); err != nil {
			t.Fatal(err)
		}
		clk.Advance(time.Minute)
	}

	seen := map[string]bool{}
	counts := map[rune]int{}
	for _, m := range consoleLine.FindAllStringSubmatch(console.String(), -1) {
		if seen[m[1]] {
			t.Fatalf("the code %s was printed twice", m[1])
		}
		seen[m[1]] = true
		for _, r := range compact(m[1]) {
			counts[r]++
		}
	}
	if len(seen) != printed {
		t.Fatalf("%d codes of the form on the console, want %d", len(seen), printed)
	}
	if len(counts) != 32 {
		t.Errorf("%d different characters in %d codes, want all 32 of the alphabet", len(counts), printed)
	}
	// 3,840 characters over 32 symbols is 120 of each, give or take 11: far outside
	// 60 to 200 is a source that is not uniform.
	for r, n := range counts {
		if n < 60 || n > 200 {
			t.Errorf("%q came %d times in %d characters, want about 120", r, n, printed*12)
		}
	}
}

// ---------------------------------------------------------------------------
// The session and its cookie
// ---------------------------------------------------------------------------

func TestTheLocalSessionCookieIsQpSessionWithNoPrefixAndNoSecure(t *testing.T) {
	l := startLocal(t, localSetup{max: 12 * time.Hour})

	a := l.signIn(l.code())
	raw := a.header.Values("Set-Cookie")
	if len(raw) != 1 || !regexp.MustCompile(`^qp-session=[A-Za-z0-9_-]{43}; Path=/; Max-Age=43200; HttpOnly; SameSite=Strict$`).MatchString(raw[0]) {
		t.Fatalf("the sign-in sets %q, want one qp-session cookie: Path=/, Max-Age=43200, HttpOnly, SameSite=Strict, no Domain, no Secure, no prefix", raw)
	}
	cookie := a.cookie("qp-session")
	if cookie == nil || cookie.Name != authn.LocalCookieName || cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.MaxAge != 43200 {
		t.Fatalf("the cookie is %+v", cookie)
	}
	session := &http.Cookie{Name: cookie.Name, Value: cookie.Value}

	if me := l.get("/v1/me", session); me.status != http.StatusOK {
		t.Errorf("the next request with the cookie answered %d %q, want 200: signed in", me.status, me.body)
	}
	// The OIDC mode's name is no session here: the one cookie is qp-session.
	other := &http.Cookie{Name: authn.CookieName, Value: cookie.Value}
	if me := l.get("/v1/me", other); me.status != http.StatusUnauthorized || me.problemCode() != "auth.required" {
		t.Errorf("a request with the OIDC mode's cookie name answered %d %q, want 401 auth.required", me.status, me.body)
	}

	want := `"name":"sign-in","line":"a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix"`
	if !strings.Contains(l.logs.String(), want) {
		t.Errorf("the start log lacks %s:\n%s", want, l.logs.String())
	}
}

func TestSigningOutOfTheLocalModeReadsTheLocalCookie(t *testing.T) {
	l := startLocal(t, localSetup{})
	cookie := l.signedIn()

	// The sign-out asks for the session's cookie alone, and in this mode it is qp-session.
	elsewhere := &http.Cookie{Name: authn.CookieName, Value: cookie.Value}
	if a := l.send(http.MethodPost, "/auth/logout", "", "", elsewhere); a.status != http.StatusUnauthorized || a.problemCode() != "auth.required" {
		t.Errorf("signing out with the OIDC mode's cookie name answered %d %q, want 401 auth.required", a.status, a.body)
	}
	if n := l.count("select count(*) from sessions"); n != 1 {
		t.Fatalf("%d sessions after a sign-out that named no session, want it kept", n)
	}

	a := l.send(http.MethodPost, "/auth/logout", "", "", cookie)
	var out struct{ EndSessionURL string }
	if err := json.Unmarshal([]byte(a.body), &out); err != nil || a.status != http.StatusOK || out.EndSessionURL != "/" {
		t.Fatalf("signing out answered %d %q, want 200 and the root, which is where the local mode goes", a.status, a.body)
	}
	if cleared := a.cookie("qp-session"); cleared == nil || cleared.MaxAge >= 0 || cleared.Secure {
		t.Errorf("the sign-out sets %+v, want qp-session cleared", cleared)
	}
	if n := l.count("select count(*) from sessions"); n != 0 {
		t.Errorf("%d sessions after the sign-out, want none", n)
	}
	if me := l.get("/v1/me", cookie); me.status != http.StatusUnauthorized || me.problemCode() != "auth.session-ended" {
		t.Errorf("the cookie of a session signed out answered %d %q, want 401 auth.session-ended", me.status, me.body)
	}
}

func TestTheLocalSessionEndsWhenIdleAndAtItsAbsoluteEnd(t *testing.T) {
	endedWithItsCookieCleared := func(a answer) bool {
		cleared := a.cookie("qp-session")
		return a.status == http.StatusUnauthorized && a.problemCode() == "auth.session-ended" && cleared != nil && cleared.MaxAge < 0
	}

	t.Run("idle", func(t *testing.T) {
		l := startLocal(t, localSetup{idle: time.Hour, max: 12 * time.Hour})
		cookie := l.signedIn()
		l.clock.Advance(59 * time.Minute)
		if a := l.get("/v1/me", cookie); a.status != http.StatusOK {
			t.Fatalf("a request after 59 minutes idle answered %d %q, want 200", a.status, a.body)
		}
		l.clock.Advance(time.Hour)
		if a := l.get("/v1/me", cookie); !endedWithItsCookieCleared(a) {
			t.Errorf("a request after an hour idle answered %d %q, want the session ended, qp-session cleared", a.status, a.body)
		}
	})

	t.Run("at its absolute end", func(t *testing.T) {
		l := startLocal(t, localSetup{idle: time.Hour, max: 2 * time.Hour})
		cookie := l.signedIn()
		for range 2 {
			l.clock.Advance(50 * time.Minute)
			if a := l.get("/v1/me", cookie); a.status != http.StatusOK {
				t.Fatalf("a request 50 minutes after the last answered %d %q, want 200", a.status, a.body)
			}
		}
		l.clock.Advance(20 * time.Minute)
		if a := l.get("/v1/me", cookie); !endedWithItsCookieCleared(a) {
			t.Errorf("a request at the session's absolute end answered %d %q, want the session ended", a.status, a.body)
		}
	})
}

func TestTheLocalCookieIsNeverSetOffALoopbackOrigin(t *testing.T) {
	var console lockedBuffer
	d := dbtest.New(t)
	s := d.Store(t)
	local := authn.NewLocal(s, &console, &url.URL{Scheme: "https", Host: "platform.example.com"})
	local.Sessions().Idle, local.Sessions().Max = time.Hour, 12*time.Hour
	if err := local.PrintCode(context.Background()); err != nil {
		t.Fatal(err)
	}
	code := codeOf(t, console.String())

	rec := httptest.NewRecorder()
	if err := local.SignIn(context.Background(), rec, code); err == nil {
		t.Error("the sign-in succeeded for an origin that is no loopback")
	}
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Errorf("a sign-in for an origin that is no loopback set %v, want no cookie", cookies)
	}
	if rows := codeRows(t, d, s); len(rows) != 1 || rows[0].used {
		t.Errorf("rows %+v, want the code left unused: a refusal spends nothing", rows)
	}
}

// codeOf is the code of a console that holds one.
func codeOf(t *testing.T, console string) string {
	t.Helper()
	m := regexp.MustCompile(`with the code (` + groups + `) `).FindStringSubmatch(console)
	if m == nil {
		t.Fatalf("the console shows no code:\n%s", console)
	}
	return m[1]
}

// ---------------------------------------------------------------------------
// The limits: ten minutes, five tries, one at a time, once a minute
// ---------------------------------------------------------------------------

func TestACodeExpiresAfterTenMinutesAndDiesAfterFiveWrongTries(t *testing.T) {
	t.Run("it signs in at 9 minutes 59 seconds", func(t *testing.T) {
		l := startLocal(t, localSetup{})
		l.clock.Advance(10*time.Minute - time.Second)
		if a := l.signIn(l.code()); a.status != http.StatusNoContent {
			t.Errorf("a code of 9m59s answered %d %q, want 204", a.status, a.body)
		}
	})

	t.Run("it is expired at ten minutes", func(t *testing.T) {
		l := startLocal(t, localSetup{})
		l.clock.Advance(10 * time.Minute)
		if a := l.signIn(l.code()); !refusedAsInvalid(a) {
			t.Errorf("a code of 10 minutes answered %d %q, want 401 auth.code-invalid", a.status, a.body)
		}
	})

	t.Run("four wrong tries leave it good", func(t *testing.T) {
		l := startLocal(t, localSetup{})
		for range 4 {
			if a := l.signIn(wrongCode); !refusedAsInvalid(a) {
				t.Fatalf("a wrong code answered %d %q, want 401 auth.code-invalid", a.status, a.body)
			}
		}
		if rows := l.codeRows(); len(rows) != 1 || rows[0].tries != 4 {
			t.Errorf("rows %+v, want one code with 4 tries counted", rows)
		}
		if a := l.signIn(l.code()); a.status != http.StatusNoContent {
			t.Errorf("the code after four wrong tries answered %d %q, want 204", a.status, a.body)
		}
	})

	t.Run("five wrong tries kill it, and a new one is good", func(t *testing.T) {
		l := startLocal(t, localSetup{})
		for range 5 {
			l.signIn(wrongCode)
		}
		dead := l.code()
		if a := l.signIn(dead); !refusedAsInvalid(a) {
			t.Fatalf("the code after five wrong tries answered %d %q, want 401 auth.code-invalid", a.status, a.body)
		}
		if rows := l.codeRows(); len(rows) != 1 || rows[0].tries != 5 || rows[0].used {
			t.Errorf("rows %+v, want one code with 5 tries and unused: it died of its tries", rows)
		}

		l.clock.Advance(time.Minute)
		if a := l.askForACode(); a.status != http.StatusNoContent {
			t.Fatalf("asking for a new code answered %d %q, want 204", a.status, a.body)
		}
		if fresh := l.code(); fresh == dead {
			t.Fatal("the new code is the dead one")
		}
		if a := l.signIn(l.code()); a.status != http.StatusNoContent {
			t.Errorf("the new code answered %d %q, want 204", a.status, a.body)
		}
	})

	t.Run("a code of no shape counts as a wrong try", func(t *testing.T) {
		l := startLocal(t, localSetup{})
		for _, typed := range []string{"x", "ABCD-EFGH", "not a code at all", "ABCD-EFGH-JKMU"} {
			if a := l.signIn(typed); !refusedAsInvalid(a) {
				t.Errorf("%q answered %d %q, want 401 auth.code-invalid", typed, a.status, a.body)
			}
		}
		if rows := l.codeRows(); len(rows) != 1 || rows[0].tries != 4 {
			t.Errorf("rows %+v, want 4 tries counted: a guess that cannot match is still a guess", rows)
		}
	})

	t.Run("a wrong try counts against every live code, so five kill them all", func(t *testing.T) {
		l := startLocal(t, localSetup{})
		first := l.code()
		l.clock.Advance(time.Minute + time.Second)
		l.askForACode()
		second := l.code()
		if first == second {
			t.Fatal("the second code is the first")
		}
		for range 5 {
			l.signIn(wrongCode)
		}
		for _, row := range l.codeRows() {
			if row.tries != 5 {
				t.Errorf("a code has %d tries counted, want 5: a wrong try is against every live code", row.tries)
			}
		}
		for _, code := range []string{first, second} {
			if a := l.signIn(code); !refusedAsInvalid(a) {
				t.Errorf("a code killed by tries answered %d %q, want 401 auth.code-invalid", a.status, a.body)
			}
		}
	})
}

func TestOneCodeSignsInOnceWhenManyUseItAtTheSameTime(t *testing.T) {
	l := startLocal(t, localSetup{})
	code := l.code()

	const tries = 16
	answers := make([]answer, tries)
	var wg sync.WaitGroup
	for i := range tries {
		wg.Go(func() { answers[i] = l.signIn(code) })
	}
	wg.Wait()

	var signedIn, refused int
	for _, a := range answers {
		switch {
		case a.status == http.StatusNoContent && a.cookie(authn.LocalCookieName) != nil:
			signedIn++
		case refusedAsInvalid(a):
			refused++
		default:
			t.Errorf("an answer was %d %q, want 204 with a session or 401 auth.code-invalid", a.status, a.body)
		}
	}
	if signedIn != 1 || refused != tries-1 {
		t.Errorf("%d signed in and %d were refused, want 1 and %d: a code is used once", signedIn, refused, tries-1)
	}
	if n := l.count("select count(*) from sessions"); n != 1 {
		t.Errorf("%d sessions, want 1", n)
	}
}

// Both sign-ins read the code as live before either has used it: the code's row is held by
// the test's own transaction, so that each waits at the moment of using it. The row decides
// which of them uses it, and the other finds it used.
func TestTwoSignInsThatBothFoundTheCodeLiveUseItOnce(t *testing.T) {
	l := startLocal(t, localSetup{})
	code := l.code()

	ctx := context.Background()
	holder, err := l.db.Connect(t, l.db.OwnerConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(ctx) }()
	if _, err := holder.Exec(ctx, "select set_config('app.org', $1, true)", l.store.Org().String()); err != nil {
		t.Fatal(err)
	}
	if _, err := holder.Exec(ctx, "update local_codes set tries = tries"); err != nil {
		t.Fatal(err)
	}

	answers := make([]answer, 2)
	var wg sync.WaitGroup
	for i := range answers {
		wg.Go(func() { answers[i] = l.signIn(code) })
	}
	time.Sleep(500 * time.Millisecond)
	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()

	signedIn, refused := 0, 0
	for _, a := range answers {
		switch {
		case a.status == http.StatusNoContent && a.cookie(authn.LocalCookieName) != nil:
			signedIn++
		case refusedAsInvalid(a):
			refused++
		default:
			t.Errorf("an answer was %d %q, want 204 with a session or 401 auth.code-invalid", a.status, a.body)
		}
	}
	if signedIn != 1 || refused != 1 {
		t.Errorf("%d signed in and %d were refused, want 1 and 1: the code is used once whatever each read before", signedIn, refused)
	}
	if n := l.count("select count(*) from sessions"); n != 1 {
		t.Errorf("%d sessions, want 1", n)
	}
}

func TestANewCodeIsPrintedAtMostOnceAMinute(t *testing.T) {
	l := startLocal(t, localSetup{})
	first := l.code()

	tooSoon := l.askForACode()
	if tooSoon.status != http.StatusTooManyRequests || tooSoon.problemCode() != "auth.code-too-soon" || titleOf(tooSoon) != tooSoonTitle {
		t.Fatalf("asking right after the start's code answered %d %q, want 429 auth.code-too-soon", tooSoon.status, tooSoon.body)
	}
	if tooSoon.header.Get("Retry-After") == "" {
		t.Error("the refusal names no Retry-After")
	}
	l.clock.Advance(59 * time.Second)
	if a := l.askForACode(); a.status != http.StatusTooManyRequests {
		t.Errorf("asking at 59 seconds answered %d %q, want 429", a.status, a.body)
	}
	if got := l.printed(); len(got) != 1 {
		t.Fatalf("%d codes on the console after refusals, want the start's alone", len(got))
	}

	l.clock.Advance(2 * time.Second)
	if a := l.askForACode(); a.status != http.StatusNoContent || a.body != "" {
		t.Fatalf("asking at 61 seconds answered %d %q, want 204", a.status, a.body)
	}
	if got := l.printed(); len(got) != 2 || got[0] != first || got[1] == first {
		t.Fatalf("the console shows %v, want the start's code and a new one", got)
	}
	if a := l.askForACode(); a.status != http.StatusTooManyRequests {
		t.Errorf("asking again at once answered %d %q, want 429", a.status, a.body)
	}

	// The code printed before is still good, until it is used or ends.
	if a := l.signIn(first); a.status != http.StatusNoContent {
		t.Errorf("the first code, after a second was printed, answered %d %q, want 204", a.status, a.body)
	}
}

func TestHousekeepingDeletesTheCodesThatEnded(t *testing.T) {
	var console lockedBuffer
	clk := &clock{now: time.Now()}
	d := dbtest.New(t)
	s := d.Store(t)
	local := authn.NewLocal(s, &console, &url.URL{Scheme: "http", Host: "localhost:8080"})
	local.Sessions().Idle, local.Sessions().Max, local.Sessions().Clock = time.Hour, 12*time.Hour, clk.Now
	if err := local.PrintCode(context.Background()); err != nil {
		t.Fatal(err)
	}
	clk.Advance(9 * time.Minute)
	if err := local.PrintCode(context.Background()); err != nil {
		t.Fatal(err)
	}

	clk.Advance(2 * time.Minute) // the first ended a minute ago, the second has 8 left
	if err := local.Sessions().Housekeep(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rows := codeRows(t, d, s); len(rows) != 1 || !rows[0].expiresAt.After(clk.Now()) {
		t.Errorf("rows %+v, want the code that has not ended alone", rows)
	}
}

// ---------------------------------------------------------------------------
// Where the local sign-in answers
// ---------------------------------------------------------------------------

func TestTheLocalModesHostCheckAdmitsLoopbackNamesAlone(t *testing.T) {
	l := startLocal(t, localSetup{})
	right, err := json.Marshal(map[string]string{"code": l.code()})
	if err != nil {
		t.Fatal(err)
	}
	wrong, err := json.Marshal(map[string]string{"code": wrongCode})
	if err != nil {
		t.Fatal(err)
	}
	port := ":" + l.port

	admitted := 0
	for _, tc := range []struct {
		host     string
		admitted bool
	}{
		{"localhost" + port, true},
		{"127.0.0.1" + port, true},
		{"[::1]" + port, true},
		{"LOCALHOST" + port, true},
		{"127.0.0.2" + port, false},
		{"localhost.evil.example" + port, false},
		{"localhost:1", false},
		{"localhost", false},
		{"platform.example.com", false},
		{"rebind.example.com" + port, false},
	} {
		// A name that is admitted reaches the sign-in, which refuses a wrong code. One that
		// is not never reaches it, even with the right code: it signs nobody in and
		// counts no try.
		if tc.admitted {
			admitted++
			if a := l.send(http.MethodPost, "/auth/local", tc.host, string(wrong)); !refusedAsInvalid(a) {
				t.Errorf("Host %q answered %d %q, want the sign-in's own refusal, 401 auth.code-invalid", tc.host, a.status, a.body)
			}
			continue
		}
		a := l.send(http.MethodPost, "/auth/local", tc.host, string(right))
		if a.status != http.StatusMisdirectedRequest || a.problemCode() != "request.wrong-host" || a.cookie(authn.LocalCookieName) != nil {
			t.Errorf("Host %q answered %d %q, want 421 request.wrong-host and no session", tc.host, a.status, a.body)
		}
	}
	if rows := l.codeRows(); len(rows) != 1 || rows[0].used || rows[0].tries != admitted {
		t.Errorf("rows %+v, want the code unused with %d tries, those of the admitted names: refused names touch nothing", rows, admitted)
	}
	if a := l.send(http.MethodPost, "/auth/local", "127.0.0.1"+port, string(right)); a.status != http.StatusNoContent {
		t.Errorf("the right code on an admitted name answered %d %q, want 204", a.status, a.body)
	}
}

// With no provider there is nobody to send a person to or to hear back from: the
// sign-in's two OIDC routes answer 404, in the plain text the web app answers an
// unknown /auth/ path with, and neither redirects nor sets a cookie.
func TestTheOIDCRoutesAre404InTheLocalMode(t *testing.T) {
	l := startLocal(t, localSetup{})

	for _, path := range []string{
		"/auth/login", "/auth/login?return=/runs",
		"/auth/callback", "/auth/callback?code=a-code&state=a-state&iss=https://keycloak.example.com/realms/example",
	} {
		a := l.get(path)

		if a.status != http.StatusNotFound || !strings.HasPrefix(a.header.Get("Content-Type"), "text/plain") {
			t.Errorf("GET %s answered %d %q as %q, want 404 in plain text", path, a.status, a.body, a.header.Get("Content-Type"))
		}
		if a.location() != "" || len(a.header.Values("Set-Cookie")) != 0 {
			t.Errorf("GET %s redirects to %q and sets %v, want neither", path, a.location(), a.header.Values("Set-Cookie"))
		}
	}
}

// A session of the local mode is the local admin's, of issuer local: a row of the mode
// whose person is of another issuer is no session, as in the other mode.
func TestALocalSessionOfAnotherIssuersPersonIsNone(t *testing.T) {
	ctx := context.Background()
	st := dbtest.New(t).Store(t)
	sessions := authn.NewLocal(st, io.Discard, &url.URL{Scheme: "http", Host: "localhost:8080"}).Sessions()
	sessions.Idle, sessions.Max = time.Hour, 12*time.Hour
	for _, tc := range []struct {
		issuer string
		holds  bool
	}{
		{authn.LocalIssuer, true},
		{"https://keycloak.example.com/realms/example", false},
	} {
		rec := httptest.NewRecorder()
		person := authn.Principal{Issuer: tc.issuer, Subject: authn.LocalSubject, Name: "Local admin"}
		if err := sessions.Begin(ctx, rec, person, "local", nil, "", "", nil); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8080/v1/me", nil)
		req.AddCookie(rec.Result().Cookies()[0])

		_, err := sessions.Resolve(ctx, req)

		var p *problem.Problem
		switch {
		case tc.holds && err != nil:
			t.Errorf("a session of issuer %s resolved to %v, want it held", tc.issuer, err)
		case !tc.holds && (!errors.As(err, &p) || p.Code != "auth.session-ended"):
			t.Errorf("a session of issuer %s resolved to %v, want auth.session-ended", tc.issuer, err)
		}
	}
}

func TestTheLocalRoutesAre404WithAnIssuer(t *testing.T) {
	p := newPlatform(t, setup{})
	handler := *p.handler.Load()

	for _, tc := range []struct{ name, path, body string }{
		{"the sign-in with a code", "/auth/local", `{"code":"ABCD-EFGH-JKMN"}`},
		{"the sign-in with a body that is no code", "/auth/local", `{"nonsense":`},
		{"the sign-in with no body", "/auth/local", ``},
		{"a new code", "/auth/local/code", ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, p.url.String()+tc.path, strings.NewReader(tc.body))
			req.Header.Set("X-Quorum-Platform", "1")
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			got := answer{status: rec.Code, header: rec.Header(), body: rec.Body.String()}
			if got.status != http.StatusNotFound || got.problemCode() != "route.not-found" {
				t.Errorf("answered %d %q, want 404 route.not-found: with an issuer the local routes are not there", got.status, got.body)
			}
			if got.cookie(authn.LocalCookieName) != nil {
				t.Error("the answer sets the local cookie")
			}
		})
	}
}
