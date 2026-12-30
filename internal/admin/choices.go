// Package admin says what the platform chose: how people sign in, how the hop to the pod is served, what the
// database is, whether the storage is encrypted, which releases of quorum are read, what the policy does, how
// much an upload may hold, which CI issuers it trusts and how the first admin is named. Decision 31's lines are
// written here, once, in ChoiceLines: the start log prints them, and GET /v1/admin/choices answers them, which the
// platform page draws word for word.
package admin

import (
	"context"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The modes of the sign-in, the states of the hop to the pod and the states of the database's TLS, as the
// response names them.
const (
	SignInOIDC  = "oidc"
	SignInLocal = "local"

	TransportTLS      = "tls"
	TransportInFront  = "tls-in-front"
	TransportLoopback = "loopback"
)

// SignIn is how people sign in.
type SignIn struct {
	Mode        string `json:"mode" enum:"oidc,local" doc:"oidc: an identity provider; local: a one-time code printed on the console, for this machine alone."`
	IssuerHost  string `json:"issuerHost,omitempty" doc:"The host of the identity provider, which names it. Absent in the local mode."`
	IdleSeconds int64  `json:"idleSeconds,omitempty" doc:"How long a session may sit unused before it ends, in seconds. Absent in the local mode."`
	MaxSeconds  int64  `json:"maxSeconds,omitempty" doc:"How long a session may last at most, in seconds. Absent in the local mode."`
	StepUpACR   string `json:"stepUpAcr,omitempty" doc:"The acr a sign-in must be of before a change of who can do what. Absent when the operator names none, and its strength is then not checked."`
}

// Certificate is the pair the app's port serves.
type Certificate struct {
	Name      string    `json:"name" doc:"The name the certificate is for."`
	ExpiresAt time.Time `json:"expiresAt" doc:"When it expires."`
}

// Transport is how the hop to the pod is served.
type Transport struct {
	State       string       `json:"state" enum:"tls,tls-in-front,loopback" doc:"tls: TLS to the pod. tls-in-front: TLS ends in front of the platform, so the hop to the pod is plaintext. loopback: plaintext on this machine's loopback."`
	Certificate *Certificate `json:"certificate,omitempty" doc:"The certificate the pod serves. Present for tls."`
}

// Database is what the platform found of the database it is connected to.
type Database struct {
	Version  string `json:"version" doc:"The server's version."`
	Tables   int    `json:"tables" doc:"How many tables hold their rows under forced row-level security."`
	Role     string `json:"role" doc:"The role the platform connects as."`
	OwnsNone bool   `json:"ownsNone" doc:"Whether the role owns none of the tables and has no BYPASSRLS, so that the policies bind it."`
	TLS      string `json:"tls" enum:"verified,unverified,none" doc:"verified: encrypted, and the server's certificate checked. unverified: encrypted, not checked. none: not encrypted."`
}

// Quorum is the releases of quorum the platform reads.
type Quorum struct {
	First string `json:"first,omitempty" doc:"The oldest release it reads. Absent when it holds none."`
	Last  string `json:"last,omitempty" doc:"The newest release it holds, whose later patches it reads too. Absent when it holds none."`
	Held  int    `json:"held" doc:"How many releases it holds."`
}

// Policy is what the content security policy does.
type Policy struct {
	Enforced bool `json:"enforced" doc:"Whether the policy is enforced, and not report-only."`
	Reports  int  `json:"reports" doc:"How many reports of the policy were received since the platform started."`
}

// Uploads is what an upload may hold and how many are read at once.
type Uploads struct {
	Cap    int64 `json:"cap" doc:"The most bytes a result may hold."`
	AtOnce int   `json:"atOnce" doc:"How many results are read at once."`
}

// CITrust is what the platform trusts of CI: the issuers whose tokens it checks, and how long the submit token it gives for
// one lives.
type CITrust struct {
	Issuers      []string `json:"issuers" nullable:"false" doc:"The host of each CI issuer whose tokens the platform checks, with its port when the issuer's URL names one. Empty when none is trusted: results then arrive by upload, or from a terminal with a person's sign-in."`
	TokenSeconds int      `json:"tokenSeconds" doc:"How long a submit token lives, in seconds."`
}

// Bootstrap is the first admin's variable, when it is set.
type Bootstrap struct {
	Admins int `json:"admins" doc:"How many admins the organization has among the people who can sign in: once there is one, the variable does nothing."`
}

// Choices is what the platform chose, as structured fields and as the lines that say them.
type Choices struct {
	SignIn           SignIn            `json:"signIn" doc:"How people sign in."`
	Transport        Transport         `json:"transport" doc:"How the hop to the pod is served."`
	Database         *Database         `json:"database,omitempty" doc:"What the platform found of its database."`
	Audit            *audit.ChainCheck `json:"audit,omitempty" doc:"What the last check of the audit trail's chain found. Absent before the first, and with no database."`
	StorageEncrypted *bool             `json:"storageEncrypted,omitempty" doc:"What the deployer states of the volume's encryption. Absent when it states nothing."`
	Quorum           Quorum            `json:"quorum" doc:"The releases of quorum it reads."`
	Policy           Policy            `json:"policy" doc:"What the content security policy does."`
	Uploads          Uploads           `json:"uploads" doc:"What an upload may hold."`
	CI               CITrust           `json:"ci" doc:"What the platform trusts of CI."`
	Bootstrap        *Bootstrap        `json:"bootstrap,omitempty" doc:"The first admin's variable, when it is set."`
	Lines            []string          `json:"lines" nullable:"false" doc:"What the platform chose, one line for each, in the order a person reads them: what the start log prints and the platform page draws word for word."`
}

func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func idleAndMax(s SignIn) (idle, max string) {
	return config.ShortDuration(time.Duration(s.IdleSeconds) * time.Second), config.ShortDuration(time.Duration(s.MaxSeconds) * time.Second)
}

func (c Choices) signInLine() string {
	if c.SignIn.Mode == SignInLocal {
		return "a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix"
	}
	idle, max := idleAndMax(c.SignIn)
	return fmt.Sprintf("the identity provider at %s, a confidential client with PKCE S256; sessions end after %s idle and %s at most", c.SignIn.IssuerHost, idle, max)
}

func (c Choices) stepUpLine() string {
	line := "a change of who can do what needs a sign-in from the last " + plural(int(authn.StepUpFor/time.Minute), "minute")
	switch {
	case c.SignIn.Mode == SignInLocal:
		return line + ", with a new code from the console"
	case c.SignIn.StepUpACR == "":
		return line + "; its strength is not checked, set QUORUM_PLATFORM_OIDC_STEP_UP_ACR to name one"
	default:
		return fmt.Sprintf("%s, with the acr %q", line, c.SignIn.StepUpACR)
	}
}

func (c Choices) transportLine() string {
	switch {
	case c.Transport.State == TransportTLS && c.Transport.Certificate != nil:
		return "TLS to the pod, certificate for " + c.Transport.Certificate.Name + ", expires " + c.Transport.Certificate.ExpiresAt.UTC().Format(time.DateOnly)
	case c.Transport.State == TransportLoopback:
		return "plaintext on this machine's loopback"
	default:
		return "TLS ends in front of the platform: the hop to the pod is plaintext"
	}
}

func (d Database) line() string {
	tls := map[string]string{"verified": "verified", "unverified": "used, not verified"}[d.TLS]
	if tls == "" {
		tls = "not used"
	}
	owns := "which owns none of them and has no BYPASSRLS"
	if !d.OwnsNone {
		owns = "which owns some of them or has BYPASSRLS"
	}
	return fmt.Sprintf("PostgreSQL %s, row-level security forced on %s; the platform connects as %s, %s; TLS %s",
		d.Version, plural(d.Tables, "table"), d.Role, owns, tls)
}

func (c Choices) storageLine() string {
	switch {
	case c.StorageEncrypted == nil:
		return "the volume's encryption is not stated: set QUORUM_PLATFORM_STORAGE_ENCRYPTED (the chart's config.storageEncrypted)"
	case *c.StorageEncrypted:
		return "encrypted at rest, as the deployer states"
	default:
		return "not encrypted at rest, as the deployer states"
	}
}

func (q Quorum) line() string {
	if q.First == "" {
		return "reads no release of quorum: every result is stored, not read"
	}
	return fmt.Sprintf("reads results of quorum %s (%s held); a newer one is stored, not read, until the platform is updated", contracts.Span(q.First, q.Last), plural(q.Held, "release"))
}

func (p Policy) line() string {
	since := plural(p.Reports, "report") + " since start"
	if p.Enforced {
		return "content security policy enforced, " + since
	}
	return "report-only, " + since
}

// words says a list as people do: a, b and c.
func words(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

func (t CITrust) line() string {
	if len(t.Issuers) == 0 {
		return "no CI issuer is trusted: results arrive by upload, or from a terminal with a person's sign-in"
	}
	publish := "it publishes"
	if len(t.Issuers) > 1 {
		publish = "each publishes"
	}
	lives := plural(t.TokenSeconds, "second")
	if t.TokenSeconds%60 == 0 {
		lives = plural(t.TokenSeconds/60, "minute")
	}
	return fmt.Sprintf("CI tokens from %s, checked against the keys %s, which the platform fetches; a submit token lives %s",
		words(t.Issuers), publish, lives)
}

func (c Choices) auditLine() string {
	kept := "every act is recorded in a hash chain, checked each day; "
	if c.Audit == nil {
		return kept + "not checked yet"
	}
	kept += "checked " + c.Audit.At.UTC().Format("2006-01-02 15:04 UTC")
	if !c.Audit.Holds {
		return fmt.Sprintf("%s: the chain is broken at entry %d (%s)", kept, c.Audit.BrokenAt, c.Audit.Why)
	}
	entries := fmt.Sprintf("%d entries", c.Audit.Entries)
	if c.Audit.Entries == 1 {
		entries = "1 entry"
	}
	return kept + ", " + entries + ", the chain holds"
}

func (b Bootstrap) line() string {
	named := "named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; "
	if b.Admins == 0 {
		return named + "no admin yet"
	}
	return named + plural(b.Admins, "admin") + " now, so it does nothing"
}

// ChoiceLines is what the platform chose, one line each, in the order a person reads them: Decision 31's lines,
// the one place their words are written. The start log prints them and the response of GET /v1/admin/choices
// carries them as lines, which the platform page draws word for word. Each is its name, a colon and what it says.
// A line the choices hold nothing for is left out: the database's and the audit trail's, with no database, and
// the first admin's, when the variable is not set.
func ChoiceLines(c Choices) []string {
	lines := []string{
		"sign-in: " + c.signInLine(),
		"step-up: " + c.stepUpLine(),
		"transport: " + c.transportLine(),
	}
	if c.Database != nil {
		lines = append(lines, "database: "+c.Database.line())
	}
	lines = append(lines,
		"storage: "+c.storageLine(),
		"runner: none: this version validates nothing itself; results arrive by upload or from CI",
		"key custody: none: the platform holds no provider key in this version",
	)
	if c.Database != nil {
		lines = append(lines, "audit: "+c.auditLine())
	}
	lines = append(lines,
		"quorum: "+c.Quorum.line(),
		"policy: "+c.Policy.line(),
		"uploads: results up to "+api.Size(c.Uploads.Cap)+fmt.Sprintf(", %d read at once", c.Uploads.AtOnce),
		"ci: "+c.CI.line(),
	)
	if c.Bootstrap != nil {
		lines = append(lines, "first admin: "+c.Bootstrap.line())
	}
	return lines
}

// Source is what the choices are read from: the settings, the certificate the app's port serves now, the
// database, the releases held and the counters.
type Source struct {
	Config config.Config
	// Leaf is the certificate the app's port serves now, which a rotation changes; none with no pair.
	Leaf func() *x509.Certificate
	// Store is the database. None, and the database's line and the first admin's are left out.
	Store     *store.Store
	Contracts *contracts.Contracts
	Metrics   *obs.Metrics
	// SignInIssuer is the issuer of the people who can sign in, which the server computes once: the first
	// admin's line counts the admins among them.
	SignInIssuer string
	// UploadsAtOnce is how many uploads are read at once, which the ingest package holds and this one does
	// not import: the server hands it over.
	UploadsAtOnce int
	// SubmitTokenLifetime is how long a submit token lives, which the package that mints them holds and this one does
	// not import: the server hands it over.
	SubmitTokenLifetime time.Duration
}

func (s Source) transport() Transport {
	var leaf *x509.Certificate
	if s.Leaf != nil {
		leaf = s.Leaf()
	}
	switch {
	case leaf != nil:
		name := leaf.Subject.CommonName
		if len(leaf.DNSNames) > 0 {
			name = leaf.DNSNames[0]
		}
		return Transport{State: TransportTLS, Certificate: &Certificate{Name: name, ExpiresAt: leaf.NotAfter.UTC()}}
	case config.LoopbackAddress(s.Config.Listen) || s.Config.LocalPublishedOnLoopback:
		return Transport{State: TransportLoopback}
	default:
		return Transport{State: TransportInFront}
	}
}

// ciTrust is the hosts of the issuers the platform trusts, always a list: none is [] and not null.
func (s Source) ciTrust() CITrust {
	hosts := make([]string, 0, len(s.Config.CI.Issuers))
	for _, issuer := range s.Config.CI.Issuers {
		if parsed, err := url.Parse(issuer); err == nil {
			hosts = append(hosts, parsed.Host)
		}
	}
	return CITrust{Issuers: hosts, TokenSeconds: int(s.SubmitTokenLifetime / time.Second)}
}

func (s Source) signIn() SignIn {
	if s.Config.OIDC == nil {
		return SignIn{Mode: SignInLocal}
	}
	return SignIn{
		Mode: SignInOIDC, IssuerHost: s.Config.OIDC.IssuerHost(),
		IdleSeconds: int64(s.Config.SessionIdle / time.Second), MaxSeconds: int64(s.Config.SessionMax / time.Second),
		StepUpACR: s.Config.OIDC.StepUpACR,
	}
}

// Choices reads what the platform chose, as of now.
func (s Source) Choices(ctx context.Context) (Choices, error) {
	cfg := s.Config
	choices := Choices{
		SignIn: s.signIn(), Transport: s.transport(), StorageEncrypted: cfg.StorageEncrypted,
		Policy:  Policy{Enforced: !cfg.CSPReportOnly},
		Uploads: Uploads{Cap: cfg.MaxResultBytes, AtOnce: s.UploadsAtOnce},
		CI:      s.ciTrust(),
	}
	if choices.Uploads.Cap <= 0 {
		choices.Uploads.Cap = config.DefaultMaxResultBytes
	}
	if s.Metrics != nil {
		choices.Policy.Reports = s.Metrics.CSPReportCount()
	}
	if first, last := s.Contracts.Range(); first != "" {
		choices.Quorum = Quorum{First: first, Last: last, Held: len(s.Contracts.Versions())}
	}
	if s.Store != nil {
		facts, err := s.Store.DatabaseFacts(ctx)
		if err != nil {
			return Choices{}, err
		}
		choices.Database = &Database{Version: facts.Version, Tables: facts.Tables, Role: facts.Role, OwnsNone: facts.OwnsNone, TLS: string(facts.TLS)}
		err = s.Store.WithOrgRead(ctx, func(q *db.Queries) error {
			var err error
			if choices.Audit, err = audit.LastCheck(ctx, q); err != nil || cfg.BootstrapAdmin == "" {
				return err
			}
			choices.Bootstrap = &Bootstrap{}
			choices.Bootstrap.Admins, err = countAdmins(ctx, q, s.SignInIssuer)
			return err
		})
		if err != nil {
			return Choices{}, err
		}
	}
	choices.Lines = ChoiceLines(choices)
	return choices, nil
}

func countAdmins(ctx context.Context, q *db.Queries, issuer string) (int, error) {
	n, err := q.CountOrganizationAdmins(ctx, issuer)
	return int(n), err
}

type choicesOutput struct{ Body Choices }

// Register adds GET /v1/admin/choices, which needs settings.read: an admin's.
func Register(a huma.API, reg *routes.Registry, source Source) {
	api.Register(a, reg, huma.Operation{
		OperationID: "get-choices",
		Method:      http.MethodGet,
		Path:        "/v1/admin/choices",
		Summary:     "What the platform chose",
		Description: "Each choice of the deployment as fields and as the lines that say it, the lines the start log prints. " +
			"The response holds no secret: no database address or password, no client secret and no session key.",
		Tags: []string{"admin"},
	}, authz.SettingsRead, func(ctx context.Context, _ *struct{}) (*choicesOutput, error) {
		choices, err := source.Choices(ctx)
		if err != nil {
			return nil, err
		}
		return &choicesOutput{Body: choices}, nil
	})
}
