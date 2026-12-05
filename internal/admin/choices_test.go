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
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

const (
	oidcSignIn  = "sign-in: the identity provider at keycloak.example.com, a confidential client with PKCE S256; sessions end after 1h idle and 12h at most"
	localSignIn = "sign-in: a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix"
	runner      = "runner: none: this version reads uploaded results only; runners arrive with 9b, after 0.3.0"
	custody     = "key custody: none: the platform holds no provider key in this version"
	audit       = "audit: no audit store yet: it arrives in 0.2.0, and the log records each admin action without its content"
	quorum      = "quorum: reads results of quorum 0.18.0 to 0.19.0 (2 releases held); a newer one is stored, not read, until the platform is updated"
	database    = "database: PostgreSQL 16.4, row-level security forced on 15 tables; the platform connects as quorum_platform_app, which owns none of them and has no BYPASSRLS; TLS not used"
	unstated    = "storage: the volume's encryption is not stated: set QUORUM_PLATFORM_STORAGE_ENCRYPTED (the chart's config.storageEncrypted)"
	uploads     = "uploads: results up to 16.0 MiB, 4 read at once"
	enforced    = "policy: content security policy enforced, 0 reports since start"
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
		Quorum:           admin.Quorum{First: "0.18.0", Last: "0.19.0", Held: 2},
		Policy:           admin.Policy{Enforced: true},
		Uploads:          admin.Uploads{Cap: 16 << 20, AtOnce: 4},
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
				oidcSignIn,
				"transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, audit, quorum, enforced, uploads,
			},
		},
		{
			"the local mode on this machine's loopback, nothing stated",
			storage(local(base()), nil),
			[]string{localSignIn, "transport: plaintext on this machine's loopback", database, unstated, runner, custody, audit, quorum, enforced, uploads},
		},
		{
			"TLS that ends in front of the platform",
			storage(transport(base(), admin.TransportInFront, nil), &no),
			[]string{
				oidcSignIn, "transport: TLS ends in front of the platform: the hop to the pod is plaintext",
				database, "storage: not encrypted at rest, as the deployer states", runner, custody, audit, quorum, enforced, uploads,
			},
		},
		{
			"a policy that only reports, and reports received",
			policy(storage(base(), &yes), false, 3),
			[]string{
				oidcSignIn, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, audit, quorum, "policy: report-only, 3 reports since start", uploads,
			},
		},
		{
			"one report is a report",
			policy(base(), true, 1),
			[]string{
				oidcSignIn, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, audit, quorum, "policy: content security policy enforced, 1 report since start", uploads,
			},
		},
		{
			"the bootstrap variable, with no admin yet",
			bootstrap(base(), 0),
			[]string{
				oidcSignIn, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, audit, quorum, enforced, uploads,
				"first admin: named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; no admin yet",
			},
		},
		{
			"the bootstrap variable, with two admins",
			bootstrap(base(), 2),
			[]string{
				oidcSignIn, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, audit, quorum, enforced, uploads,
				"first admin: named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; 2 admins now, so it does nothing",
			},
		},
		{
			"the bootstrap variable, with one admin",
			bootstrap(base(), 1),
			[]string{
				oidcSignIn, "transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01",
				database, "storage: encrypted at rest, as the deployer states", runner, custody, audit, quorum, enforced, uploads,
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
		if got := admin.ChoiceLines(c)[2]; got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	c.Database = nil
	for _, line := range admin.ChoiceLines(c) {
		if strings.HasPrefix(line, "database:") {
			t.Errorf("with no database a line still says %q", line)
		}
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
		if got := choices.Lines[1]; got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// The name is the first DNS name, else the common name.
	leaf.DNSNames = nil
	choices, _ := admin.Source{Config: pod, Leaf: pair}.Choices(context.Background())
	if got := choices.Lines[1]; got != "transport: TLS to the pod, certificate for common.example.com, expires 2027-01-02" {
		t.Errorf("a certificate with no DNS name reads %q, want its common name", got)
	}
}

func TestTheSourceReadsTheSettingsAndTheCounters(t *testing.T) {
	cfg := platformtest.OIDCConfig()
	cfg.SessionIdle, cfg.SessionMax = 30*time.Minute, 8*time.Hour
	cfg.CSPReportOnly = true
	metrics := obs.NewMetrics()
	metrics.CountCSPReport("script-src")
	metrics.CountCSPReport("img-src")

	choices, err := admin.Source{Config: cfg, Metrics: metrics}.Choices(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"sign-in: the identity provider at keycloak.example.com, a confidential client with PKCE S256; sessions end after 30m idle and 8h at most",
		"transport: TLS ends in front of the platform: the hop to the pod is plaintext",
		unstated, runner, custody, audit,
		"quorum: reads no release of quorum: every result is stored, not read",
		"policy: report-only, 2 reports since start",
		"uploads: results up to 16.0 MiB, 4 read at once",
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
	if choices.Database == nil || choices.Database.Tables != 15 || !choices.Database.OwnsNone || choices.Database.Role != "quorum_platform_app" {
		t.Errorf("the database is %+v, want the app's role under 15 forced tables", choices.Database)
	}
	if choices.Bootstrap == nil || choices.Bootstrap.Admins != 1 {
		t.Errorf("the bootstrap is %+v, want the variable set and the one admin of the issuer counted", choices.Bootstrap)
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
