package admin_test

import (
	"context"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/admin"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

const (
	oidcSignIn  = "sign-in: the identity provider at keycloak.example.com, a confidential client with PKCE S256; sessions end after 1h idle and 12h at most"
	localSignIn = "sign-in: a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix"
	anyStrength = "step-up: a change of who can do what needs a sign-in from the last 10 minutes; its strength is not checked, set QUORUM_PLATFORM_OIDC_STEP_UP_ACR to name one"
	localStepUp = "step-up: a change of who can do what needs a sign-in from the last 10 minutes, with a new code from the console"
	runner      = "runner: none: this version validates nothing itself; results arrive by upload or from CI"
	custody     = "key custody: none: the platform holds no provider key in this version"
	unchecked   = "audit: every act is recorded in a hash chain, checked each day; not checked yet"
	quorum      = "quorum: reads results of quorum 0.18.0 to 0.22.x (6 releases held); a newer one is stored, not read, until the platform is updated"
	database    = "database: PostgreSQL 16.4, row-level security forced on 15 tables; the platform connects as quorum_platform_app, which owns none of them and has no BYPASSRLS; TLS not used"
	unstated    = "storage: the volume's encryption is not stated: set QUORUM_PLATFORM_STORAGE_ENCRYPTED (the chart's config.storageEncrypted)"
	uploads     = "uploads: results up to 16.0 MiB, 4 read at once"
	enforced    = "policy: content security policy enforced, 0 reports since start"
	ciGitHub    = "ci: CI tokens from token.actions.githubusercontent.com, checked against the keys it publishes, which the platform fetches; a submit token lives 10 minutes"
)

// base is a deployment behind an issuer, with its pair, its database, a stated volume and the policy enforced.
func base() admin.Choices {
	yes := true
	return admin.Choices{
		SignIn:    admin.SignIn{Mode: admin.SignInOIDC, IssuerHost: "keycloak.example.com", IdleSeconds: 3600, MaxSeconds: 43200},
		Transport: admin.Transport{State: admin.TransportTLS, Certificate: &admin.Certificate{Name: "platform.example.com", ExpiresAt: time.Date(2027, 3, 1, 23, 59, 0, 0, time.UTC)}},
		Database:  &admin.Database{Version: "16.4", Tables: 15, Role: "quorum_platform_app", OwnsNone: true, TLS: "none"},
		// A deployer's statement, true here.
		StorageEncrypted: &yes,
		Quorum:           admin.Quorum{First: "0.18.0", Last: "0.22.0", Held: 6},
		Policy:           admin.Policy{Enforced: true},
		Uploads:          admin.Uploads{Cap: 16 << 20, AtOnce: 4},
		CI:               admin.CITrust{Issuers: []string{"token.actions.githubusercontent.com"}, TokenSeconds: 600},
	}
}

func TestTheChoicesSayWhatThisDeploymentChose(t *testing.T) {
	transport := func(c admin.Choices, state string, certificate *admin.Certificate) admin.Choices {
		c.Transport = admin.Transport{State: state, Certificate: certificate}
		return c
	}
	storage := func(c admin.Choices, encrypted *bool) admin.Choices {
		c.StorageEncrypted = encrypted
		return c
	}
	policy := func(c admin.Choices, enforced bool, reports int) admin.Choices {
		c.Policy = admin.Policy{Enforced: enforced, Reports: reports}
		return c
	}
	bootstrap := func(c admin.Choices, admins int) admin.Choices {
		c.Bootstrap = &admin.Bootstrap{Admins: admins}
		return c
	}
	local := func(c admin.Choices) admin.Choices {
		c.SignIn = admin.SignIn{Mode: admin.SignInLocal}
		return transport(c, admin.TransportLoopback, nil)
	}
	yes, no := true, false

	cases := []struct {
		name    string
		choices admin.Choices
		want    []string
	}{
		{
			"an issuer, a pair, a stated volume and the policy enforced",
			base(),
			[]string{
				oidcSignIn, anyStrength,
				"transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, unchecked, quorum, enforced, uploads, ciGitHub,
			},
		},
		{
			"the local mode on this machine's loopback, nothing stated",
			storage(local(base()), nil),
			[]string{localSignIn, localStepUp, "transport: plaintext on this machine's loopback", database, unstated, runner, custody, unchecked, quorum, enforced, uploads, ciGitHub},
		},
		{
			"TLS that ends in front of the platform",
			storage(transport(base(), admin.TransportInFront, nil), &no),
			[]string{
				oidcSignIn, anyStrength, "transport: TLS ends in front of the platform: the hop to the pod is plaintext",
				database, "storage: not encrypted at rest, as the deployer states", runner, custody, unchecked, quorum, enforced, uploads, ciGitHub,
			},
		},
		{
			"a policy that only reports, and reports received",
			policy(storage(base(), &yes), false, 3),
			[]string{
				oidcSignIn, anyStrength, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, unchecked, quorum, "policy: report-only, 3 reports since start", uploads, ciGitHub,
			},
		},
		{
			"one report is a report",
			policy(base(), true, 1),
			[]string{
				oidcSignIn, anyStrength, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, unchecked, quorum, "policy: content security policy enforced, 1 report since start", uploads, ciGitHub,
			},
		},
		{
			"the bootstrap variable, with no admin yet",
			bootstrap(base(), 0),
			[]string{
				oidcSignIn, anyStrength, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, unchecked, quorum, enforced, uploads, ciGitHub,
				"first admin: named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; no admin yet",
			},
		},
		{
			"the bootstrap variable, with two admins",
			bootstrap(base(), 2),
			[]string{
				oidcSignIn, anyStrength, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, unchecked, quorum, enforced, uploads, ciGitHub,
				"first admin: named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; 2 admins now, so it does nothing",
			},
		},
		{
			"the bootstrap variable, with one admin",
			bootstrap(base(), 1),
			[]string{
				oidcSignIn, anyStrength, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, unchecked, quorum, enforced, uploads, ciGitHub,
				"first admin: named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; 1 admin now, so it does nothing",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := admin.ChoiceLines(tc.choices); !slices.Equal(got, tc.want) {
				t.Errorf("the lines are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

func TestTheStepUpLineNamesTheStrengthAsked(t *testing.T) {
	named := base()
	named.SignIn.StepUpACR = "urn:example:acr:passkey"

	const want = `step-up: a change of who can do what needs a sign-in from the last 10 minutes, with the acr "urn:example:acr:passkey"`
	if got := admin.ChoiceLines(named)[1]; got != want {
		t.Errorf("the line is %q, want %q", got, want)
	}
}

func TestTheAuditLineSaysWhatTheLastCheckFound(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	const kept = "audit: every act is recorded in a hash chain, checked each day; "
	for _, tc := range []struct {
		name  string
		check *audit.ChainCheck
		want  string
	}{
		{"no check yet", nil, unchecked},
		{"a chain that holds", &audit.ChainCheck{At: at, Entries: 1204, Holds: true}, kept + "checked 2026-01-02 03:04 UTC, 1204 entries, the chain holds"},
		{"one entry", &audit.ChainCheck{At: at, Entries: 1, Holds: true}, kept + "checked 2026-01-02 03:04 UTC, 1 entry, the chain holds"},
		{"no entry", &audit.ChainCheck{At: at, Holds: true}, kept + "checked 2026-01-02 03:04 UTC, 0 entries, the chain holds"},
		{"a broken chain", &audit.ChainCheck{At: at, Entries: 811, BrokenAt: 812, Why: audit.Changed}, kept + "checked 2026-01-02 03:04 UTC: the chain is broken at entry 812 (changed)"},
	} {
		c := base()
		c.Audit = tc.check
		if got := admin.ChoiceLines(c); !slices.Contains(got, tc.want) {
			t.Errorf("%s: the lines are\n%s\nwant among them\n%s", tc.name, strings.Join(got, "\n"), tc.want)
		}
	}
}

func TestTheDatabaseLineSaysWhatTheConnectionIs(t *testing.T) {
	c := base()
	for _, tc := range []struct {
		name     string
		database admin.Database
		want     string
	}{
		{"verified", admin.Database{Version: "17.0", Tables: 15, Role: "app", OwnsNone: true, TLS: "verified"}, "database: PostgreSQL 17.0, row-level security forced on 15 tables; the platform connects as app, which owns none of them and has no BYPASSRLS; TLS verified"},
		{"encrypted, not checked", admin.Database{Version: "17.0", Tables: 15, Role: "app", OwnsNone: true, TLS: "unverified"}, "database: PostgreSQL 17.0, row-level security forced on 15 tables; the platform connects as app, which owns none of them and has no BYPASSRLS; TLS used, not verified"},
		{"a role that owns tables", admin.Database{Version: "17.0", Tables: 1, Role: "owner", TLS: "none"}, "database: PostgreSQL 17.0, row-level security forced on 1 table; the platform connects as owner, which owns some of them or has BYPASSRLS; TLS not used"},
	} {
		c.Database = &tc.database
		if got := admin.ChoiceLines(c)[3]; got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	c.Database = nil
	for _, line := range admin.ChoiceLines(c) {
		if strings.HasPrefix(line, "database:") || strings.HasPrefix(line, "audit:") {
			t.Errorf("with no database a line still says %q", line)
		}
	}
}

func TestTheChoicesSayTheCIIssuers(t *testing.T) {
	c := base()
	for _, tc := range []struct {
		name string
		ci   admin.CITrust
		want string
	}{
		{"GitHub's", admin.CITrust{Issuers: []string{"token.actions.githubusercontent.com"}, TokenSeconds: 600}, ciGitHub},
		{"none", admin.CITrust{Issuers: []string{}, TokenSeconds: 600}, "ci: no CI issuer is trusted: results arrive by upload, or from a terminal with a person's sign-in"},
		{"no list at all", admin.CITrust{TokenSeconds: 600}, "ci: no CI issuer is trusted: results arrive by upload, or from a terminal with a person's sign-in"},
		{"two issuers, one on a port", admin.CITrust{Issuers: []string{"ci.example.com", "127.0.0.1:5556"}, TokenSeconds: 600},
			"ci: CI tokens from ci.example.com and 127.0.0.1:5556, checked against the keys each publishes, which the platform fetches; a submit token lives 10 minutes"},
		{"three issuers", admin.CITrust{Issuers: []string{"a.example.com", "b.example.com", "c.example.com"}, TokenSeconds: 600},
			"ci: CI tokens from a.example.com, b.example.com and c.example.com, checked against the keys each publishes, which the platform fetches; a submit token lives 10 minutes"},
		{"a token that lives a minute", admin.CITrust{Issuers: []string{"ci.example.com"}, TokenSeconds: 60},
			"ci: CI tokens from ci.example.com, checked against the keys it publishes, which the platform fetches; a submit token lives 1 minute"},
	} {
		c.CI = tc.ci
		lines := admin.ChoiceLines(c)
		if !slices.Contains(lines, tc.want) {
			t.Errorf("%s: the lines are\n%s\nwant %q among them", tc.name, strings.Join(lines, "\n"), tc.want)
		}
	}
}

func TestTheSourceReadsTheCIIssuersAsHosts(t *testing.T) {
	cfg := platformtest.OIDCConfig()
	cfg.CI.Issuers = []string{"https://token.actions.githubusercontent.com", "http://127.0.0.1:5556", "https://ci.example.com/oidc"}

	choices, err := admin.Source{Config: cfg, SubmitTokenLifetime: 10 * time.Minute}.Choices(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	want := admin.CITrust{Issuers: []string{"token.actions.githubusercontent.com", "127.0.0.1:5556", "ci.example.com"}, TokenSeconds: 600}
	if !slices.Equal(choices.CI.Issuers, want.Issuers) || choices.CI.TokenSeconds != want.TokenSeconds {
		t.Errorf("the CI choices are %+v, want %+v", choices.CI, want)
	}

	cfg.CI.Issuers = nil
	choices, err = admin.Source{Config: cfg, SubmitTokenLifetime: 10 * time.Minute}.Choices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if choices.CI.Issuers == nil || len(choices.CI.Issuers) != 0 {
		t.Errorf("with none trusted the issuers are %#v, want an empty list that is written as [] and never null", choices.CI.Issuers)
	}
}

func TestTheQuorumLineSaysWhenNoReleaseIsHeld(t *testing.T) {
	c := base()
	c.Quorum = admin.Quorum{}
	if got := admin.ChoiceLines(c); !slices.Contains(got, "quorum: reads no release of quorum: every result is stored, not read") {
		t.Errorf("the lines are %q, want the one for a platform that holds no release", got)
	}
}

func TestTheTransportIsReadFromTheListenerAndThePair(t *testing.T) {
	leaf := &x509.Certificate{Subject: pkix.Name{CommonName: "common.example.com"}, DNSNames: []string{"localhost"}, NotAfter: time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)}
	pod, loopback := platformtest.OIDCConfig(), platformtest.LocalConfig()
	published := platformtest.OIDCConfig()
	published.OIDC = nil
	published.LocalPublishedOnLoopback = true
	pair := func() *x509.Certificate { return leaf }
	none := func() *x509.Certificate { return nil }

	cases := []struct {
		name string
		cfg  config.Config
		leaf func() *x509.Certificate
		want string
	}{
		{"a pair", pod, pair, "transport: TLS to the pod, certificate for localhost, expires 2027-01-02"},
		{"a pair on the loopback", loopback, pair, "transport: TLS to the pod, certificate for localhost, expires 2027-01-02"},
		{"no pair on a pod's address", pod, none, "transport: TLS ends in front of the platform: the hop to the pod is plaintext"},
		{"no pair function at all", pod, nil, "transport: TLS ends in front of the platform: the hop to the pod is plaintext"},
		{"a loopback listener", loopback, none, "transport: plaintext on this machine's loopback"},
		{"a published loopback port", published, none, "transport: plaintext on this machine's loopback"},
	}
	for _, tc := range cases {
		choices, err := admin.Source{Config: tc.cfg, Leaf: tc.leaf}.Choices(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if got := choices.Lines[2]; got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// The name is the first DNS name, else the common name.
	leaf.DNSNames = nil
	choices, _ := admin.Source{Config: pod, Leaf: pair}.Choices(context.Background())
	if got := choices.Lines[2]; got != "transport: TLS to the pod, certificate for common.example.com, expires 2027-01-02" {
		t.Errorf("a certificate with no DNS name reads %q, want its common name", got)
	}
}

func TestTheSourceReadsTheSettingsAndTheCounters(t *testing.T) {
	cfg := platformtest.OIDCConfig()
	cfg.SessionIdle, cfg.SessionMax = 30*time.Minute, 8*time.Hour
	cfg.OIDC.StepUpACR = "gold"
	cfg.CSPReportOnly = true
	metrics := obs.NewMetrics()
	metrics.CountCSPReport("script-src")
	metrics.CountCSPReport("img-src")
	cfg.CI.Issuers = []string{"https://token.actions.githubusercontent.com"}

	choices, err := admin.Source{Config: cfg, Metrics: metrics, UploadsAtOnce: 4, SubmitTokenLifetime: 10 * time.Minute}.Choices(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"sign-in: the identity provider at keycloak.example.com, a confidential client with PKCE S256; sessions end after 30m idle and 8h at most",
		"step-up: a change of who can do what needs a sign-in from the last 10 minutes, with the acr \"gold\"",
		"transport: TLS ends in front of the platform: the hop to the pod is plaintext",
		unstated, runner, custody,
		"quorum: reads no release of quorum: every result is stored, not read",
		"policy: report-only, 2 reports since start",
		"uploads: results up to 16.0 MiB, 4 read at once",
		ciGitHub,
	}
	if !slices.Equal(choices.Lines, want) {
		t.Errorf("the lines are\n%s\nwant\n%s", strings.Join(choices.Lines, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheAdminReadsWhatThePlatformChoseAndNoOneElseDoes(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{BootstrapAdmin: "ada"})
	adminCookie, _ := p.SignIn("ada", authz.Admin)
	triager, _ := p.SignIn("tia", authz.Triager)
	viewer, _ := p.SignIn("vic", authz.Viewer)

	rec := p.Do(http.MethodGet, "/v1/admin/choices", adminCookie, "")

	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d %q", rec.Code, rec.Body)
	}
	var choices admin.Choices
	if err := json.Unmarshal(rec.Body.Bytes(), &choices); err != nil {
		t.Fatal(err)
	}
	if want := admin.ChoiceLines(choices); !slices.Equal(choices.Lines, want) {
		t.Errorf("the response's lines are\n%q\nwant what ChoiceLines writes of its fields\n%q", choices.Lines, want)
	}
	if choices.Database == nil || choices.Database.Tables != 25 || !choices.Database.OwnsNone || choices.Database.Role != "quorum_platform_app" {
		t.Errorf("the database is %+v, want the app's role under 25 forced tables", choices.Database)
	}
	if choices.Audit != nil {
		t.Errorf("the audit trail was checked as %+v, want no check before the first", choices.Audit)
	}
	if choices.Bootstrap == nil || choices.Bootstrap.Admins != 1 {
		t.Errorf("the bootstrap is %+v, want the variable set and the one admin of the issuer counted", choices.Bootstrap)
	}
	if choices.CI.TokenSeconds != 600 || choices.CI.Issuers == nil || len(choices.CI.Issuers) != 0 {
		t.Errorf("the CI choices are %+v, want a submit token of 600 seconds and no issuer, as the platform under test trusts none", choices.CI)
	}
	if choices.SignIn.Mode != admin.SignInOIDC || choices.SignIn.IssuerHost != p.IssuerHost {
		t.Errorf("the sign-in is %+v, want the issuer %s", choices.SignIn, p.IssuerHost)
	}
	// What the platform says of itself holds no address of the database, no password and no key.
	for _, secret := range []string{"postgres://", "password", "secret"} {
		if strings.Contains(strings.ToLower(rec.Body.String()), secret) {
			t.Errorf("the response holds %q: %s", secret, rec.Body)
		}
	}

	for name, cookie := range map[string]*http.Cookie{"a triager": triager, "a viewer": viewer} {
		if got := p.Do(http.MethodGet, "/v1/admin/choices", cookie, ""); got.Code != http.StatusForbidden {
			t.Errorf("%s read the choices: %d %q", name, got.Code, got.Body)
		}
	}
	if got := p.Do(http.MethodGet, "/v1/admin/choices", nil, ""); got.Code != http.StatusUnauthorized {
		t.Errorf("a request with no session read the choices: %d %q", got.Code, got.Body)
	}
}

func TestTheChoicesNameTheirPermission(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	for _, route := range p.Registry.Routes() {
		if route.Pattern == "/v1/admin/choices" && route.Permission != authz.SettingsRead {
			t.Errorf("GET /v1/admin/choices needs %q, want settings.read", route.Permission)
		}
	}
}
