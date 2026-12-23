package server_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

// signInServer is the whole server in the OIDC mode, run as serve runs it, its
// secrets read from files, signing people in through the test provider.
type signInServer struct {
	*platformtest.Running
	cfg          config.Config
	deps         server.Deps
	db           *dbtest.DB
	provider     *oidctest.Provider
	clientSecret string
	key          []byte
	keyText      string
}

// startSignIn starts one that signs these people in, or Ada when it is given none, the first of whom is the
// organization's first admin. A route of its own, GET /v1/breaks, panics while it holds the person who asked.
func startSignIn(t *testing.T, logs io.Writer, people ...oidctest.User) *signInServer {
	t.Helper()
	var broken routes.Registry
	broken.Add(routes.Route{Method: http.MethodGet, Pattern: "/v1/breaks", Permission: routes.Session, Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if p, err := authn.Require(r.Context()); err != nil || p.Name == "" || p.Email == "" {
			t.Errorf("the handler that breaks was given %+v and %v, want a person", p, err)
		}
		panic("the handler broke")
	})})
	if len(people) == 0 {
		people = []oidctest.User{{Subject: "ada", Name: "Ada Lovelace", Email: "ada@example.com"}}
	}
	appLn, internalLn := platformtest.ListenOnLoopback(t), platformtest.ListenOnLoopback(t)
	public := &url.URL{Scheme: "http", Host: appLn.Addr().String()}
	random := make([]byte, 16)
	_, _ = rand.Read(random)
	s := &signInServer{clientSecret: "the-client-secret-" + hex.EncodeToString(random), key: make([]byte, 32)}
	_, _ = rand.Read(s.key)
	s.keyText = base64.StdEncoding.EncodeToString(s.key)
	s.provider = oidctest.New(t, oidctest.Options{
		ClientID: "quorum-platform", ClientSecret: s.clientSecret, RedirectURI: public.String() + "/auth/callback",
		Users: people,
	})

	// The files a Secret mounts, each ending in a line break, as kubectl writes them.
	dir := t.TempDir()
	secretFile, keyFile := filepath.Join(dir, "client-secret"), filepath.Join(dir, "session-key")
	for file, content := range map[string]string{secretFile: s.clientSecret, keyFile: s.keyText} {
		if err := os.WriteFile(file, []byte(fmt.Sprintln(content)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s.cfg = config.Config{
		Listen: appLn.Addr().String(), InternalListen: internalLn.Addr().String(), PublicURL: public, Role: "api",
		OIDC: &config.OIDC{
			Issuer: s.provider.URL(), ClientID: "quorum-platform", ClientSecretFile: secretFile, SessionKeyFile: keyFile,
		},
		SessionIdle: time.Hour, SessionMax: 12 * time.Hour,
		// An admin may add a project, upload and decide.
		BootstrapAdmin: people[0].Subject,
	}
	secrets, problems := authn.Load(s.cfg, config.ReadFile)
	if len(problems) != 0 {
		t.Fatalf("authn.Load: %v", problems)
	}
	s.db = dbtest.New(t)
	s.deps = server.Deps{
		Logger: platformtest.NewLogger(logs), Store: s.db.Store(t), Secrets: secrets,
		AppListener: appLn, InternalListener: internalLn, Registry: &broken,
	}
	s.Running = platformtest.Run(t, s.cfg, s.deps)
	return s
}

// send is a request a browser that follows no redirect makes with the cookies it holds.
func (s *signInServer) send(t *testing.T, method, target, body string, cookies []*http.Cookie) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet {
		req.Header.Set("X-Quorum-Platform", "1")
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp
}

// signIn signs a person in through the provider, by the login at path, and returns the cookies of their session.
func (s *signInServer) signIn(t *testing.T, subject, path string, session []*http.Cookie) []*http.Cookie {
	t.Helper()
	login := s.send(t, http.MethodGet, s.cfg.PublicURL.String()+path, "", session)
	callback, err := s.provider.Authorize(nil, login.Header.Get("Location"), subject)
	if err != nil {
		t.Fatal(err)
	}
	resp := s.send(t, http.MethodGet, callback.String(), "", login.Cookies())
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("the callback answered %d", resp.StatusCode)
	}
	return resp.Cookies()
}

// exchange is one request the test made and its response, kept whole.
type exchange struct {
	name   string
	status int
	header http.Header
	body   string
}

func (e exchange) cookie(name string) *http.Cookie {
	for _, c := range (&http.Response{Header: e.header}).Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestNoSecretReachesALogAResponseOrAMetric(t *testing.T) {
	var logs platformtest.LockedBuffer
	s := startSignIn(t, &logs)
	ctx := context.Background()
	public := s.cfg.PublicURL.String()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var exchanges []exchange
	do := func(name, method, target, body string, header map[string]string, cookies ...*http.Cookie) exchange {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		for key, value := range header {
			req.Header.Set(key, value)
		}
		for _, c := range cookies {
			if c == nil {
				t.Fatalf("%s: a cookie it needs was never set", name)
			}
			req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		e := exchange{name: name, status: resp.StatusCode, header: resp.Header, body: string(raw)}
		exchanges = append(exchanges, e)
		return e
	}
	send := func(name, method, target string, header map[string]string, cookies ...*http.Cookie) exchange {
		t.Helper()
		return do(name, method, target, "", header, cookies...)
	}
	// sendJSON is a request that changes something, as the web app sends one.
	sendJSON := func(name, method, target, body string, cookies ...*http.Cookie) exchange {
		t.Helper()
		return do(name, method, target, body, map[string]string{"X-Quorum-Platform": "1", "Content-Type": "application/json"}, cookies...)
	}

	// A sign-in, who is signed in, a sign-out.
	login := send("the login", http.MethodGet, public+"/auth/login?return=/runs", nil)
	authorize, err := url.Parse(login.header.Get("Location"))
	if login.status != http.StatusFound || err != nil {
		t.Fatalf("GET /auth/login answered %d to %q", login.status, login.header.Get("Location"))
	}
	var verifier string
	conn := s.db.Connect(t, s.db.OwnerConfig)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", s.deps.Store.Org().String()); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, "select verifier from logins").Scan(&verifier); err != nil {
		t.Fatalf("reading the login's verifier: %v", err)
	}
	_ = tx.Rollback(ctx)
	binding := login.cookie("__Host-Http-qp-login")
	callback, err := s.provider.Authorize(nil, authorize.String(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	signedIn := send("the callback", http.MethodGet, callback.String(), nil, binding)
	session := signedIn.cookie(authn.CookieName)
	if signedIn.status != http.StatusFound || session == nil {
		t.Fatalf("the callback answered %d to %q, want a session", signedIn.status, signedIn.header.Get("Location"))
	}
	if me := send("GET /v1/me", http.MethodGet, public+"/v1/me", nil, session); me.status != http.StatusOK {
		t.Fatalf("GET /v1/me answered %d %q", me.status, me.body)
	}
	triageSession(t, sendJSON, public, session)
	if broke := send("a handler that breaks", http.MethodGet, public+"/v1/breaks", nil, session); broke.status != http.StatusInternalServerError {
		t.Fatalf("a handler that breaks answered %d %q", broke.status, broke.body)
	}
	if out := send("the logout", http.MethodPost, public+"/auth/logout", map[string]string{"X-Quorum-Platform": "1"}, session); out.status != http.StatusOK {
		t.Fatalf("POST /auth/logout answered %d %q", out.status, out.body)
	}
	code, metrics := get(t, "http://"+s.Internal+"/metrics")
	if code != http.StatusOK {
		t.Fatalf("/metrics answered %d", code)
	}

	var trail string
	platformtest.AsOwner(t, s.db, s.deps.Store, func(o platformtest.Owner) {
		o.Scan([]any{&trail}, "select coalesce(string_agg(e::text, chr(10)), '') from audit_entries e")
	})
	if !strings.Contains(trail, "decision.recorded") || !strings.Contains(trail, "session.ended") {
		t.Fatalf("the audit trail does not hold what the test did, so it was not searched:\n%s", trail)
	}

	issued := s.provider.Issued()
	idToken := issued[len(issued)-1]
	secrets := map[string]string{
		"the client secret":                         s.clientSecret,
		"the session key, as its file holds it":     s.keyText,
		"the session key's bytes":                   string(s.key),
		"the session cookie's value":                session.Value,
		"the value that binds a login to a browser": binding.Value,
		"the state":         authorize.Query().Get("state"),
		"the nonce":         authorize.Query().Get("nonce"),
		"the PKCE verifier": verifier,
		"the ID token":      idToken,
	}
	for i, token := range issued[:len(issued)-1] {
		secrets[fmt.Sprintf("the provider's code or token #%d", i)] = token
	}
	for name, value := range secrets {
		if len(value) < 16 {
			t.Fatalf("%s is %q, too short to search for", name, value)
		}
	}

	// Where the protocol itself carries a secret, and nowhere else: the state and the
	// nonce in the address of the provider's authorization endpoint, each cookie in the
	// Set-Cookie that sets it, and the ID token as the hint of the end-session URL.
	carries := map[string]map[string]bool{
		"the login Location":      {"the state": true, "the nonce": true},
		"the login Set-Cookie":    {"the value that binds a login to a browser": true},
		"the callback Set-Cookie": {"the session cookie's value": true},
		"the logout body":         {"the ID token": true},
	}
	found := map[string]bool{}
	for _, e := range exchanges {
		places := map[string]string{e.name + " body": e.body}
		for header, values := range e.header {
			places[e.name+" "+header] = strings.Join(values, "\n")
		}
		for place, text := range places {
			for name, value := range secrets {
				if !strings.Contains(text, value) {
					continue
				}
				if carries[place][name] {
					found[place+": "+name] = true
					continue
				}
				t.Errorf("%s holds %s", place, name)
			}
		}
	}
	for place, names := range carries {
		for name := range names {
			if !found[place+": "+name] {
				t.Errorf("%s does not hold %s: the test no longer sees what it exempts", place, name)
			}
		}
	}
	for name, value := range secrets {
		if strings.Contains(logs.String(), value) {
			t.Errorf("the log holds %s", name)
		}
		if strings.Contains(metrics, value) {
			t.Errorf("/metrics holds %s", name)
		}
		if strings.Contains(trail, value) {
			t.Errorf("the audit trail holds %s", name)
		}
	}
	if !strings.Contains(logs.String(), "panic: the handler broke") {
		t.Fatalf("the log does not hold the panic, so it was not searched for what one writes:\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), `"route":"GET /auth/callback"`) {
		t.Fatalf("the log has no request line of the callback, so it was not captured:\n%s", logs.String())
	}

	// Every label of the request counter is a route's pattern, a method and a status.
	reg, _ := server.Build(s.cfg, s.deps)
	patterns := map[string]bool{"unmatched": true}
	for _, route := range reg.Routes() {
		patterns[route.Method+" "+route.Pattern] = true
	}
	routeLabel := regexp.MustCompile(`^quorum_platform_http_requests_total\{code="(\d{3})",method="([A-Z]+)",route="([^"]*)"\}`)
	counted := 0
	for _, line := range strings.Split(metrics, "\n") {
		if !strings.HasPrefix(line, "quorum_platform_http_requests_total{") {
			continue
		}
		m := routeLabel.FindStringSubmatch(line)
		if m == nil || !patterns[m[3]] {
			t.Errorf("the request counter has a label from no closed set: %s", line)
			continue
		}
		counted++
	}
	if counted < 4 {
		t.Errorf("the request counter has %d series, want one for each route the test called", counted)
	}
}

// triageSession is what a signed-in person does with the platform besides signing in: adds a project, uploads
// results and decides findings, where each of them is refused too. The leak test searches every answer and the
// log for its secrets, so that a refusal's problem is checked as a success's body is. Each call says what
// the platform answered, since a refusal that was never made checks nothing.
func triageSession(t *testing.T, sendJSON func(name, method, target, body string, cookies ...*http.Cookie) exchange, public string, session *http.Cookie) {
	t.Helper()
	result, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", "minimal.json"))
	if err != nil {
		t.Fatal(err)
	}
	const project = "/v1/projects/example"
	for _, call := range []struct {
		name, method, target, body string
		status                     int
		// code is the problem's code a refusal answers, empty for an answer that is none.
		code string
	}{
		{"the project", http.MethodPost, "/v1/projects", `{"repository":"https://github.com/example/project","name":"Example","slug":"example"}`, http.StatusCreated, ""},
		{"the upload", http.MethodPost, project + "/runs", string(result), http.StatusCreated, ""},
		{"an upload that is no JSON", http.MethodPost, project + "/runs", "this is not a result", http.StatusUnprocessableEntity, "upload.not-json"},
		{"an upload that is no result", http.MethodPost, project + "/runs", `{"hello":"world"}`, http.StatusUnprocessableEntity, "upload.not-a-result"},
		{"the queue", http.MethodGet, project + "/findings", "", http.StatusOK, ""},
		{"the finding", http.MethodGet, project + "/findings/1", "", http.StatusOK, ""},
		{"the decision", http.MethodPost, project + "/findings/1/decisions", `{"axis":"judgement","value":"false","reason":"wrong-claim","note":"The guard is upstream.","elapsedMs":900,"run":1}`, http.StatusCreated, ""},
		{"a decision that is no decision", http.MethodPost, project + "/findings/1/decisions", `{"axis":"judgement","value":"false"}`, http.StatusUnprocessableEntity, "decision.invalid"},
		{"a decision that follows none", http.MethodPost, project + "/findings/1/decisions", `{"axis":"judgement","value":"true"}`, http.StatusConflict, "decision.conflict"},
		{"a decision of a run that holds none", http.MethodPost, project + "/findings/1/decisions", `{"axis":"lifecycle","value":"resolved","run":7}`, http.StatusUnprocessableEntity, "decision.invalid"},
		{"a decision of no finding", http.MethodPost, project + "/findings/9/decisions", `{"axis":"judgement","value":"true"}`, http.StatusNotFound, "finding.not-found"},
		{"the project and its summary", http.MethodGet, project, "", http.StatusOK, ""},
		{"the runs", http.MethodGet, project + "/runs?limit=1", "", http.StatusOK, ""},
		{"a runs cursor that is none", http.MethodGet, project + "/runs?cursor=nope", "", http.StatusUnprocessableEntity, "request.invalid"},
		{"the run", http.MethodGet, project + "/runs/1", "", http.StatusOK, ""},
		{"what the platform chose", http.MethodGet, "/v1/admin/choices", "", http.StatusOK, ""},
		{"the audit trail", http.MethodGet, "/v1/audit", "", http.StatusOK, ""},
		{"a trail's cursor that is none", http.MethodGet, "/v1/audit?cursor=nope", "", http.StatusUnprocessableEntity, "request.invalid"},
	} {
		got := sendJSON(call.name, call.method, public+call.target, call.body, session)
		if got.status != call.status {
			t.Fatalf("%s answered %d %q, want %d", call.name, got.status, got.body, call.status)
		}
		if call.code == "" {
			continue
		}
		var refusal struct{ Code string }
		if err := json.Unmarshal([]byte(got.body), &refusal); err != nil || refusal.Code != call.code {
			t.Fatalf("%s answered the problem %q, want the code %s", call.name, got.body, call.code)
		}
	}
}

// The log goes where the platform rules nothing, so it names no person: not at a sign-in, not in what an admin does to
// someone, not where a request carries a name in its address or a handler that holds a person breaks. Each of these people
// has a subject, a name and an address found nowhere else, searched for in the log of the server's whole run.
func TestNoPersonReachesTheLog(t *testing.T) {
	var logs platformtest.LockedBuffer
	person := func() oidctest.User {
		subject, name, address := rand.Text(), rand.Text(), rand.Text()
		return oidctest.User{Subject: subject, Name: "Ada " + name, Email: address + "@example.com"}
	}
	admin, member := person(), person()
	// The cleanups run last first: this one reads the log of a server that has stopped.
	t.Cleanup(func() {
		log := strings.ToLower(logs.String())
		for who, p := range map[string]oidctest.User{"the admin": admin, "the member": member} {
			address, _, _ := strings.Cut(p.Email, "@")
			for what, value := range map[string]string{"subject": p.Subject, "name": strings.TrimPrefix(p.Name, "Ada "), "address": address} {
				if strings.Contains(log, strings.ToLower(value)) {
					t.Errorf("the log holds %s's %s", who, what)
				}
			}
		}
		for _, said := range []string{
			`"route":"get /auth/callback"`, `"route":"put /v1/admin/members/{principal}"`, `"route":"get /{path...}","status":404`, `"msg":"csp report"`,
			`"msg":"a sign-in was refused","cause":"refused"`, `"msg":"internal error"`, "panic: the handler broke", `"msg":"shutting down"`,
		} {
			if !strings.Contains(log, said) {
				t.Errorf("the log does not hold %s, so it was not searched for what the test did:\n%s", said, log)
			}
		}
	})
	s := startSignIn(t, &logs, admin, member)
	public := s.cfg.PublicURL.String()
	ask := func(method, target, body string, session []*http.Cookie, want int) string {
		t.Helper()
		resp := s.send(t, method, public+target, body, session)
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s answered %d %s, want %d", method, target, resp.StatusCode, raw, want)
		}
		return string(raw)
	}

	theirs := s.signIn(t, admin.Subject, "/auth/login", nil)
	others := s.signIn(t, member.Subject, "/auth/login", nil)
	var known []struct{ ID, Subject string }
	list := ask(http.MethodGet, "/v1/admin/members", "", theirs, http.StatusOK)
	if err := json.Unmarshal([]byte(list), &known); err != nil || len(known) != 2 {
		t.Fatalf("the members are %s (%v), want both people", list, err)
	}
	id := known[0].ID
	if known[0].Subject != member.Subject {
		id = known[1].ID
	}
	ask(http.MethodPut, "/v1/admin/members/"+id, `{"role":"viewer"}`, theirs, http.StatusOK)
	ask(http.MethodPost, "/v1/teams", fmt.Sprintf(`{"slug":"review","name":%q}`, "The team of "+member.Name), theirs, http.StatusCreated)
	ask(http.MethodPut, "/v1/teams/review/members/"+id, "", theirs, http.StatusNoContent)
	ask(http.MethodPost, "/v1/teams", fmt.Sprintf(`{"slug":%q,"name":"Review"}`, member.Email), theirs, http.StatusUnprocessableEntity)
	ask(http.MethodGet, "/v1/admin/members", "", others, http.StatusForbidden)
	ask(http.MethodGet, "/v1/"+member.Subject+"?who="+url.QueryEscape(member.Email), "", theirs, http.StatusNotFound)
	ask(http.MethodPost, "/v1/csp-reports", fmt.Sprintf(`{"csp-report":{"effective-directive":"img-src","blocked-uri":"https://%s/%s"}}`, member.Email, member.Subject), nil, http.StatusNoContent)
	ask(http.MethodGet, "/v1/breaks", "", theirs, http.StatusInternalServerError)

	login := s.send(t, http.MethodGet, public+"/auth/login", "", nil)
	authorize, err := url.Parse(login.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	refused := url.Values{"state": {authorize.Query().Get("state")}, "iss": {s.provider.URL()}, "error": {member.Subject}, "error_description": {member.Name}}
	if resp := s.send(t, http.MethodGet, public+"/auth/callback?"+refused.Encode(), "", login.Cookies()); resp.StatusCode != http.StatusFound {
		t.Fatalf("a refused sign-in's callback answered %d", resp.StatusCode)
	}
	ask(http.MethodPost, "/auth/logout", "", others, http.StatusOK)
}

func TestTheStartLogNamesTheSignIn(t *testing.T) {
	var logs platformtest.LockedBuffer
	s := startSignIn(t, &logs)

	want := fmt.Sprintf(`"line":"sign-in: the identity provider at %s, a confidential client with PKCE S256; sessions end after 1h idle and 12h at most"`,
		strings.TrimPrefix(s.provider.URL(), "http://"))
	if !strings.Contains(logs.String(), want) {
		t.Errorf("the start log lacks %s:\n%s", want, logs.String())
	}
	if code, body := get(t, "http://"+s.Internal+"/readyz"); code != http.StatusOK || body != "ready" {
		t.Errorf("/readyz answered %d %q with the issuer discovered, want ready", code, body)
	}
}

// An issuer that does not answer at start leaves the platform serving and not ready,
// under its own source, until it answers.
func TestReadyzWaitsForTheIssuerUnderItsOwnSource(t *testing.T) {
	var logs platformtest.LockedBuffer
	appLn, internalLn := platformtest.ListenOnLoopback(t), platformtest.ListenOnLoopback(t)
	issuerLn := platformtest.ListenOnLoopback(t)
	issuer := "http://" + issuerLn.Addr().String()
	provider, err := oidctest.NewProvider(issuer, oidctest.Options{
		ClientID: "quorum-platform", ClientSecret: "a-secret", RedirectURI: "http://" + appLn.Addr().String() + "/auth/callback",
		Users: []oidctest.User{{Subject: "ada"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The issuer answers nothing but 503 until it is up.
	var up atomic.Bool
	issuerServer := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		provider.Handler().ServeHTTP(w, r)
	})}
	go func() { _ = issuerServer.Serve(issuerLn) }()
	t.Cleanup(func() { _ = issuerServer.Close() })
	dir := t.TempDir()
	secretFile, keyFile := filepath.Join(dir, "client-secret"), filepath.Join(dir, "session-key")
	_ = os.WriteFile(secretFile, []byte("a-secret"), 0o600)
	_ = os.WriteFile(keyFile, []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0o600)
	cfg := config.Config{
		Listen: appLn.Addr().String(), InternalListen: internalLn.Addr().String(), Role: "api",
		PublicURL:   &url.URL{Scheme: "http", Host: appLn.Addr().String()},
		OIDC:        &config.OIDC{Issuer: issuer, ClientID: "quorum-platform", ClientSecretFile: secretFile, SessionKeyFile: keyFile},
		SessionIdle: time.Hour, SessionMax: 12 * time.Hour,
	}
	secrets, problems := authn.Load(cfg, config.ReadFile)
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	s := platformtest.Run(t, cfg, server.Deps{
		Logger: platformtest.NewLogger(&logs), Store: dbtest.New(t).Store(t), Secrets: secrets,
		AppListener: appLn, InternalListener: internalLn, IssuerRetryEvery: 10 * time.Millisecond,
	})

	if code, body := get(t, "http://"+s.Internal+"/readyz"); code != http.StatusServiceUnavailable || body != "not ready: the OIDC issuer did not answer" {
		t.Errorf("/readyz answered %d %q, want 503 and the issuer's reason", code, body)
	}
	if !strings.Contains(logs.String(), `"msg":"the OIDC issuer did not answer"`) {
		t.Errorf("the log does not say the issuer did not answer:\n%s", logs.String())
	}

	up.Store(true)
	platformtest.WaitFor(t, func() bool {
		code, body, err := tryGet("http://" + s.Internal + "/readyz")
		return err == nil && code == http.StatusOK && body == "ready"
	})
}

// The local mode's secrets are a code and the cookie it buys. The code is shown on the
// console and nowhere else; the cookie's value is in the Set-Cookie that sets it and in the
// requests that carry it, and in no body, log or metric.
func TestNoCodeReachesALogAResponseOrAMetricInTheLocalMode(t *testing.T) {
	var logs, console platformtest.LockedBuffer
	clk := platformtest.NewClock(time.Now())
	cfg := platformtest.LocalConfig()
	cfg.SessionIdle, cfg.SessionMax = time.Hour, 12*time.Hour
	s := platformtest.Start(t, cfg, server.Deps{
		Logger: platformtest.NewLogger(&logs), Store: dbtest.New(t).Store(t), Console: &console, Clock: clk.Now,
	})
	ctx := context.Background()
	base := "http://" + s.App
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var exchanges []exchange
	send := func(name, method, target, body string, cookies ...*http.Cookie) exchange {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Quorum-Platform", "1")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for _, c := range cookies {
			if c == nil {
				t.Fatalf("%s: a cookie it needs was never set", name)
			}
			req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		e := exchange{name: name, status: resp.StatusCode, header: resp.Header, body: string(raw)}
		exchanges = append(exchanges, e)
		return e
	}
	codeBody := func(code string) string { return fmt.Sprintf(`{"code":%q}`, code) }
	printed := func() []string {
		var codes []string
		for _, m := range regexp.MustCompile(`with the code (\S+) \(valid 10 minutes, once\)`).FindAllStringSubmatch(console.String(), -1) {
			codes = append(codes, m[1])
		}
		return codes
	}

	first := printed()
	if len(first) != 1 {
		t.Fatalf("the console shows %d codes at start, want 1:\n%s", len(first), console.String())
	}
	send("a wrong code", http.MethodPost, base+"/auth/local", codeBody("ABCD-EFGH-JKMN"))
	signedIn := send("the sign-in", http.MethodPost, base+"/auth/local", codeBody(first[0]))
	session := signedIn.cookie(authn.LocalCookieName)
	if signedIn.status != http.StatusNoContent || session == nil {
		t.Fatalf("the sign-in answered %d %q, want a session", signedIn.status, signedIn.body)
	}
	if me := send("GET /v1/me", http.MethodGet, base+"/v1/me", "", session); me.status != http.StatusOK {
		t.Fatalf("GET /v1/me answered %d %q", me.status, me.body)
	}
	send("a used code", http.MethodPost, base+"/auth/local", codeBody(first[0]))
	send("a code too soon", http.MethodPost, base+"/auth/local/code", "")
	clk.Advance(2 * time.Minute)
	send("another code", http.MethodPost, base+"/auth/local/code", "")
	send("the logout", http.MethodPost, base+"/auth/logout", "", session)
	code, metrics := get(t, "http://"+s.Internal+"/metrics")
	if code != http.StatusOK {
		t.Fatalf("/metrics answered %d", code)
	}

	codes := printed()
	if len(codes) != 2 {
		t.Fatalf("the console shows %d codes, want 2", len(codes))
	}
	secrets := map[string]string{"the session cookie's value": session.Value}
	for i, c := range codes {
		secrets[fmt.Sprintf("code #%d", i)] = c
		secrets[fmt.Sprintf("code #%d without its dashes", i)] = strings.ReplaceAll(c, "-", "")
	}

	// The cookie's value travels where a cookie does: in the Set-Cookie that sets it. No
	// code travels anywhere, since a code is typed from the console and sent as the
	// request's body alone.
	carries := map[string]map[string]bool{"the sign-in Set-Cookie": {"the session cookie's value": true}}
	found := map[string]bool{}
	for _, e := range exchanges {
		places := map[string]string{e.name + " body": e.body}
		for header, values := range e.header {
			places[e.name+" "+header] = strings.Join(values, "\n")
		}
		for place, text := range places {
			for name, value := range secrets {
				if !strings.Contains(text, value) {
					continue
				}
				if carries[place][name] {
					found[place+": "+name] = true
					continue
				}
				t.Errorf("%s holds %s", place, name)
			}
		}
	}
	if !found["the sign-in Set-Cookie: the session cookie's value"] {
		t.Error("the sign-in's Set-Cookie does not hold the session cookie's value: the test no longer sees what it exempts")
	}
	for name, value := range secrets {
		if strings.Contains(logs.String(), value) {
			t.Errorf("the log holds %s", name)
		}
		if strings.Contains(metrics, value) {
			t.Errorf("/metrics holds %s", name)
		}
	}
	if strings.Contains(logs.String(), "sign in at") || strings.Contains(metrics, "sign in at") {
		t.Error("the console's line reached the log or the metrics")
	}
	if !strings.Contains(logs.String(), `"route":"POST /auth/local"`) {
		t.Fatalf("the log has no request line of the sign-in, so it was not captured:\n%s", logs.String())
	}

	// Every label of the request counter is a route of the registry, here too.
	reg, _ := server.Build(platformtest.LocalConfig(), server.Deps{})
	patterns := map[string]bool{"unmatched": true}
	for _, route := range reg.Routes() {
		patterns[route.Method+" "+route.Pattern] = true
	}
	routeLabel := regexp.MustCompile(`^quorum_platform_http_requests_total\{code="(\d{3})",method="([A-Z]+)",route="([^"]*)"\}`)
	for _, line := range strings.Split(metrics, "\n") {
		if !strings.HasPrefix(line, "quorum_platform_http_requests_total{") {
			continue
		}
		if m := routeLabel.FindStringSubmatch(line); m == nil || !patterns[m[3]] {
			t.Errorf("the request counter has a label from no closed set: %s", line)
		}
	}
}

func TestTheStartLogNamesTheLocalSignInAndTheConsoleHoldsItsCode(t *testing.T) {
	var logs, console platformtest.LockedBuffer
	s := platformtest.Start(t, platformtest.LocalConfig(), server.Deps{Logger: platformtest.NewLogger(&logs), Store: dbtest.New(t).Store(t), Console: &console})

	want := `"line":"sign-in: a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix"`
	if !strings.Contains(logs.String(), want) {
		t.Errorf("the start log lacks %s:\n%s", want, logs.String())
	}
	_, port, _ := net.SplitHostPort(s.App)
	line := regexp.MustCompile(`^sign in at http://localhost:` + port + `/sign-in/local with the code [0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4} \(valid 10 minutes, once\)\n$`)
	if !line.MatchString(console.String()) {
		t.Errorf("the console holds %q, want the one line that names the sign-in page and the code", console.String())
	}
	if code, body := get(t, "http://"+s.Internal+"/readyz"); code != http.StatusOK || body != "ready" {
		t.Errorf("/readyz answered %d %q, want ready", code, body)
	}
}
