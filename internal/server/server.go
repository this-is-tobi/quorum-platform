// Package server runs the platform's two listeners: the app's port, whose
// routes all come from the registry and go through the middleware, and the
// internal port, which serves the probes and the metrics and is never routed.
package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/this-is-tobi/quorum-platform/internal/admin"
	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/auditlog"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/citrust"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/device"
	"github.com/this-is-tobi/quorum-platform/internal/exports"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/identity"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/labels"
	"github.com/this-is-tobi/quorum-platform/internal/members"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/projects"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/rules"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/teams"
	"github.com/this-is-tobi/quorum-platform/internal/tokens"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
	"github.com/this-is-tobi/quorum-platform/internal/trust"
	"github.com/this-is-tobi/quorum-platform/internal/web"
)

// The default limit per source: each address 60 requests a minute with a burst of 20, the server 600 a minute, and at most
// 10 000 addresses held.
const (
	sourcePerMinute = 60
	sourceBurst     = 20
	serverPerMinute = 600
	maxSources      = 10_000
)

// Deps is what the server is given rather than makes. Every field has a default
// that is right for a server, so a caller names only what it replaces.
type Deps struct {
	// Logger receives the server's records. Default: none.
	Logger *slog.Logger
	// Metrics are the counters the internal port serves. Default: new ones.
	Metrics *obs.Metrics
	// Readiness is what /readyz reports. Default: ready.
	Readiness *Readiness
	// Store is the database the server serves from. Run refuses a connection that
	// row-level security does not bind, and keeps Readiness in step with the
	// database. Default: what Open gives.
	Store *store.Store
	// Open connects to the database when there is no Store, and is asked again every
	// OpenEvery while the database does not answer, for as long as the settings say.
	// Run closes what it gives. Default: none, so that a test of the middleware runs
	// with no database; serve always gives one.
	Open func(context.Context) (*store.Store, error)
	// OpenEvery is how often Open is asked again. Default: a second.
	OpenEvery time.Duration
	// ReadyEvery is how often the database is looked at again. Default: 5 seconds.
	ReadyEvery time.Duration
	// Registry holds routes served besides the platform's own: the server adds
	// its own routes to a copy, and never changes this one.
	Registry *routes.Registry
	// Check decides, before a handler runs, whether the request may reach it.
	// Default: a public route is served, a session's needs a session, and an atom of
	// the roles' table is refused to everyone, so a route nobody can check fails closed.
	Check func(*http.Request, routes.Route) error
	// Secrets are the client's secret and the session key authn.Load read, from which
	// Run builds the sign-in in the OIDC mode.
	Secrets *authn.Secrets
	// Sessions is the sign-in. Default: Run builds it from the settings and Store, in
	// the OIDC mode with Secrets and in the local mode with a code on Console; with no
	// Store, none, and every request is anonymous.
	Sessions *authn.Sessions
	// Console is where the local mode prints its one-time codes, which never go through
	// the logger. Default: standard error.
	Console io.Writer
	// IssuerRetryEvery is how often an issuer that did not answer is asked again.
	// Default: 10 seconds.
	IssuerRetryEvery time.Duration
	// HousekeepEvery is how often what has ended of the sessions, the logins and the
	// codes is deleted, what was stored unread is read again, and the audit trail is
	// checked when its last check is a day old. Default: 10 minutes.
	HousekeepEvery time.Duration
	// Version is the build's version, which GET /v1/config reports.
	Version string
	// Contracts are the quorum releases the platform reads results of. Default: none for the
	// routes, so that a test of the middleware needs no schema; Run loads the vendored ones.
	Contracts *contracts.Contracts
	// Web answers the shell and the assets, which every GET the registry holds no
	// other route for reaches. Default: none, so that a test of the middleware sees
	// the routes it registered alone; Run serves the app embedded in the binary.
	Web http.Handler
	// Leaf is the certificate the app's port serves now, which the platform page says the name and the expiry of.
	// Default: none; Run gives the pair it loaded, which a rotation changes.
	Leaf func() *x509.Certificate
	// Checker is what a batch of decisions asks, of each project it names, whether the person may read it and decide in it.
	// Default: the checker of the roles the store holds, which is what a test replaces to refuse one project.
	Checker triage.Checker
	// Clock is the time the TLS pair's recheck, the policy reports' allowance and the limit per source
	// are measured by, and the time decisions are dated and expire by. Default: time.Now.
	Clock func() time.Time
	// Limiter is the limit per source address that the routes anyone may call and that spend the platform's
	// time share: 60 requests a minute and a burst of 20 for each address, under 600 a minute for the server,
	// at most 10 000 addresses held, and 1,200 a minute with 100 at once for the polls of terminals that the limit
	// leaves alone. Default: that, measured by Clock.
	Limiter *api.SourceLimiter
	// AppListener and InternalListener are sockets already bound, as a service
	// manager or a test hands them over. Default: bind the configured addresses.
	AppListener, InternalListener net.Listener
	// DrainDelay is how long the server stays up after readiness turns, so that
	// endpoints drop the pod before it stops answering. Default: 5 seconds.
	DrainDelay time.Duration
	// ShutdownTimeout is how long requests in flight have to finish. Default: 20 seconds.
	ShutdownTimeout time.Duration
}

func (d Deps) withDefaults() Deps {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.Metrics == nil {
		d.Metrics = obs.NewMetrics()
	}
	if d.Readiness == nil {
		d.Readiness = &Readiness{}
	}
	if d.Clock == nil {
		d.Clock = time.Now
	}
	if d.Limiter == nil {
		d.Limiter = api.NewSourceLimiter(sourcePerMinute, sourceBurst, serverPerMinute, maxSources, d.Clock)
	}
	if d.Console == nil {
		d.Console = os.Stderr
	}
	if d.OpenEvery == 0 {
		d.OpenEvery = time.Second
	}
	if d.ReadyEvery == 0 {
		d.ReadyEvery = 5 * time.Second
	}
	if d.DrainDelay == 0 {
		d.DrainDelay = 5 * time.Second
	}
	if d.ShutdownTimeout == 0 {
		d.ShutdownTimeout = 20 * time.Second
	}
	if d.IssuerRetryEvery == 0 {
		d.IssuerRetryEvery = 10 * time.Second
	}
	if d.HousekeepEvery == 0 {
		d.HousekeepEvery = authn.HousekeepEvery
	}
	return d
}

// Build makes the API and the registry that holds every route of the platform:
// the one source the server, the openapi command and the tests read.
func Build(cfg config.Config, deps Deps) (*routes.Registry, huma.API) {
	return build(cfg, deps.withDefaults(), signInIssuer(cfg))
}

// build is Build with the issuer of the people who can sign in, which the caller computed once for everything
// that reads it: the members, the choices and the sign-in's check for an organization with no admin.
func build(cfg config.Config, deps Deps, issuer string) (*routes.Registry, huma.API) {
	reg := &routes.Registry{}
	if deps.Registry != nil {
		for _, route := range deps.Registry.Routes() {
			reg.Add(route)
		}
	}
	a := api.New(reg, api.Version)
	first, last := deps.Contracts.Range()
	api.RegisterConfig(a, reg, cfg, deps.Version, api.QuorumRange{First: first, Last: last}, rolesOf())
	api.RegisterCSPReports(a, reg, deps.Metrics, deps.Clock)
	authn.Register(a, reg, deps.Sessions)
	members.Register(a, reg, deps.Store, issuer, deps.Clock)
	teams.Register(a, reg, deps.Store, deps.Clock)
	projects.Register(a, reg, deps.Store, deps.Clock)
	trust.Register(a, reg, deps.Store, cfg.CI.Issuers, publicOrigin(cfg), deps.Clock)
	rules.Register(a, reg, deps.Store, deps.Clock)
	tokens.Register(a, reg, tokens.Deps{
		Store: deps.Store, Verifier: ciVerifier(cfg, deps.Clock), PublicURL: publicOrigin(cfg), Limiter: deps.Limiter,
		Clock: deps.Clock, Log: deps.Logger,
	})
	device.Register(a, reg, device.Deps{
		Store: deps.Store, PublicURL: publicOrigin(cfg), Limiter: deps.Limiter, Clock: deps.Clock, Log: deps.Logger,
	})
	ingest.Register(a, reg, ingestDeps(cfg, deps))
	var checker triage.Checker = authz.New(deps.Store)
	if deps.Checker != nil {
		checker = deps.Checker
	}
	triage.Register(a, reg, deps.Store, checker, deps.Clock)
	findings.Register(a, reg, deps.Store, deps.Clock)
	identity.Register(a, reg, deps.Store, deps.Clock)
	labels.Register(a, reg, deps.Store, deps.Clock)
	exports.Register(a, reg, deps.Store, deps.Clock, deps.Contracts, deps.Version)
	stats.Register(a, reg, deps.Store, deps.Clock, deps.Contracts)
	admin.Register(a, reg, choicesSource(cfg, deps, issuer))
	auditlog.Register(a, reg, deps.Store)
	addWeb(reg, deps.Web)
	return reg, a
}

// ingestDeps is what the upload and the reading of what was stored unread are given, which is the same for both: a run is
// read by the same steps whichever way it came, the proposals of what an edit moved first, and then the rules that lift a
// suppression whose re-check the run fired.
func ingestDeps(cfg config.Config, deps Deps) ingest.Deps {
	return ingest.Deps{
		Store: deps.Store, Contracts: deps.Contracts, Metrics: deps.Metrics, Limit: cfg.MaxResultBytes, Clock: deps.Clock,
		AfterRead: []ingest.AfterRead{identity.Propose, rules.Recheck, rules.Resolve},
	}
}

// ciVerifier verifies the tokens of the issuers the platform trusts of CI. It fetches their documents with the client the
// sign-in uses, which trusts the system's roots and, in the OIDC mode, the CA file beside them; the local mode has no
// CA file to read.
//
// A CA file that does not load is the settings' problem, which Run reports before it builds anything: the sign-in reads
// the same file first. It is a fault of the caller, and not of a request, when it comes here, so it is not served around.
func ciVerifier(cfg config.Config, clock func() time.Time) *citrust.Verifier {
	caFile := ""
	if cfg.OIDC != nil {
		caFile = cfg.OIDC.CAFile
	}
	client, err := authn.HTTPClient(caFile)
	if err != nil {
		panic(fmt.Sprintf("the client of the CI issuers does not build, which the sign-in's would not either: %v", err))
	}
	return citrust.New(cfg.CI.Issuers, client, clock)
}

// publicOrigin is the address people open the platform at, which a workflow that submits a result from CI is given:
// empty where no public URL is set, as in the build that only describes the API.
//
// It is the origin in the form the Host check reads it and quorum-runner writes it: the host in lower case, and no :443 on
// https or :80 on http. The public URL itself keeps the operator's spelling, which the sign-in sends as the redirect URI
// they registered, so only what is compared with the runner's --url is canonical.
func publicOrigin(cfg config.Config) string {
	if cfg.PublicURL == nil {
		return ""
	}
	return cfg.PublicURL.Scheme + "://" + canonicalHost(cfg.PublicURL.Host, cfg.PublicURL.Scheme)
}

// addWeb registers the web app's routes, all public: the shell at the root and at
// every path no other route holds, and the hashed assets. The routes that are more
// specific win, so the API's and the sign-in's keep their paths, and the handler
// itself answers 404 under /v1/, /auth/ and /assets/ for what they do not hold.
func addWeb(reg *routes.Registry, app http.Handler) {
	if app == nil {
		return
	}
	for _, pattern := range []string{"/{$}", "/{path...}", "/assets/{file...}"} {
		reg.Add(routes.Route{Method: http.MethodGet, Pattern: pattern, Permission: routes.Public, Handler: app})
	}
}

// OpenAPI is the API's document as `quorum-platform openapi` prints it and
// api/openapi.json holds it, indented, with a final newline.
func OpenAPI() ([]byte, error) {
	_, a := Build(config.Config{}, Deps{})
	document, err := json.MarshalIndent(a.OpenAPI(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(document, '\n'), nil
}

// Handler is the app's port: the registry's routes behind the middleware. The
// registry's check is authz's, which Deps.Check replaces, and the sign-in is given
// the roles it asks for.
func Handler(cfg config.Config, deps Deps) http.Handler {
	deps = deps.withDefaults()
	checker := authz.New(deps.Store)
	issuer := signInIssuer(cfg)
	wireRoles(cfg, deps, checker, issuer)
	reg, _ := build(cfg, deps, issuer)
	check := func(r *http.Request, route routes.Route) error {
		noteRoute(r, route)
		if deps.Check != nil {
			return deps.Check(r, route)
		}
		return checker.Route(r, route)
	}
	return chain(reg.Mux(check), cfg, deps)
}

// internalHandler serves the probes and the metrics. It is a mux of its own, so
// nothing the app serves is on this port and nothing here is on the app's.
func internalHandler(deps Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, "ok")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		ready, reason := deps.Readiness.status()
		switch {
		case ready:
			fmt.Fprint(w, "ready")
		case reason == "":
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, "not ready")
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, "not ready: "+reason)
		}
	})
	mux.Handle("GET /metrics", promhttp.HandlerFor(deps.Metrics.Registry, promhttp.HandlerOpts{}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

// Run serves the app's port and the internal port until ctx ends or the process
// is told to stop with SIGTERM or SIGINT. It refuses a TLS pair that does not
// load, a database role that row-level security does not bind, and an identity
// provider that names another issuer or does not state PKCE S256, before it binds
// the app's port, each as a config.Problem; it then logs its choices. In the local mode
// it then prints the first one-time code on Deps.Console, never through the logger.
//
// It waits for a database that does not answer, for as long as the settings say, and
// serves the internal port alone meanwhile, where it is alive and not ready. Told to
// stop while it waits, it stops, which is no error.
//
// On the signal, /readyz turns 503 at once, and the server goes on answering for
// the drain delay so that whatever routes to the pod stops; then both listeners
// close and requests in flight have the shutdown timeout to finish.
func Run(ctx context.Context, cfg config.Config, deps Deps) error {
	deps = deps.withDefaults()
	if deps.Contracts == nil {
		held, err := contracts.Load()
		if err != nil {
			return fmt.Errorf("the quorum contracts vendored in this binary do not load: %w", err)
		}
		deps.Contracts = held
	}
	if deps.Web == nil {
		app, err := web.New(web.Dist(), web.Policy{ReportOnly: cfg.CSPReportOnly})
		if err != nil {
			return err
		}
		deps.Web = app
	}
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, os.Interrupt)
	defer stop()

	var tlsConfig *tls.Config
	if cfg.TLSCertFile != "" {
		certs, err := loadCertificates(cfg, deps.Clock, deps.Logger)
		if err != nil {
			return err
		}
		deps.Leaf = certs.leaf
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: certs.GetCertificate}
	}
	served := make(chan error, 2)
	probes := internalPort{given: deps.InternalListener, address: cfg.InternalListen, served: served, server: &http.Server{
		Handler:           internalHandler(deps),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(deps.Logger.Handler(), slog.LevelWarn),
	}}
	defer probes.close()
	if deps.Store == nil && deps.Open != nil {
		opened, err := openDatabase(ctx, cfg, deps, &probes)
		if opened != nil {
			defer opened.Close()
		}
		if ctx.Err() != nil {
			deps.Logger.Info("told to stop while the database was awaited")
			return nil
		}
		if err != nil {
			return err
		}
		deps.Store = opened
	}
	database, err := prepareDatabase(ctx, deps)
	if err != nil {
		return err
	}
	choices, err := choicesSource(cfg, deps, signInIssuer(cfg)).Choices(ctx)
	if err != nil {
		return fmt.Errorf("reading what the platform chose: %w", err)
	}
	// The sign-in is the caller's when it gave one, and none without a database to keep
	// sessions in; else the issuer's, or, with no issuer, the one-machine code's.
	var local *authn.Local
	switch {
	case deps.Sessions != nil || deps.Store == nil:
	case cfg.OIDC != nil:
		if deps.Sessions, err = signIn(ctx, cfg, deps); err != nil {
			return err
		}
	default:
		local = authn.NewLocal(deps.Store, deps.Console, cfg.PublicURL)
		deps.Sessions = local.Sessions()
		deps.Sessions.Idle, deps.Sessions.Max, deps.Sessions.Clock = cfg.SessionIdle, cfg.SessionMax, deps.Clock
	}
	issuerAway := issuerReadiness(deps)
	app := &http.Server{
		Handler:           Handler(cfg, deps),
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          probes.server.ErrorLog,
	}

	appListener, err := bind(deps.AppListener, cfg.Listen)
	if err != nil {
		return err
	}
	if err := probes.bind(); err != nil {
		_ = appListener.Close()
		return err
	}
	logChoices(deps.Logger, cfg, choices)
	if local != nil {
		// The first code, on the console and never in the log, once the port it names is bound.
		if err := local.PrintCode(ctx); err != nil {
			_ = appListener.Close()
			return fmt.Errorf("printing the first one-time code: %w", err)
		}
	}
	var background sync.WaitGroup
	backgroundCtx, stopBackground := context.WithCancel(ctx)
	defer func() {
		stopBackground()
		background.Wait()
	}()
	inBackground := func(every time.Duration, task string, run func()) {
		background.Go(func() { keepRunning(backgroundCtx, deps.Logger, every, task, run) })
	}
	if deps.Store != nil {
		inBackground(deps.ReadyEvery, "watching the database", func() { watchDatabase(backgroundCtx, deps, &database) })
		inBackground(deps.HousekeepEvery, "deleting the tokens that ended", func() { keepTokenHouse(backgroundCtx, deps) })
		inBackground(deps.HousekeepEvery, "checking the audit trail", func() { keepAuditChecked(backgroundCtx, deps) })
		// What was stored unread for a release the platform now holds is read in the background, so that
		// the probes and the sign-in never wait for a long list, and again at each housekeeping tick: a
		// failure leaves the runs unread for the next pass.
		inBackground(deps.HousekeepEvery, "reading the results stored unread", func() { readPending(backgroundCtx, cfg, deps) })
	}
	if deps.Sessions != nil {
		if issuerAway != nil {
			inBackground(deps.IssuerRetryEvery, "looking for the issuer", func() { watchIssuer(backgroundCtx, deps, issuerAway) })
		}
		inBackground(deps.HousekeepEvery, "deleting the sessions that ended", func() {
			deps.Sessions.KeepHouse(backgroundCtx, deps.HousekeepEvery, func(err error) {
				deps.Logger.Warn("deleting the sessions, logins and codes that ended failed", "error", err.Error())
			})
		})
	}

	go func() {
		if app.TLSConfig != nil {
			served <- app.ServeTLS(appListener, "", "")
			return
		}
		served <- app.Serve(appListener)
	}()
	probes.serve()
	deps.Readiness.Set(SourceStart, true, "")

	select {
	case <-ctx.Done():
	case err := <-served:
		// A listener failed on its own: there is nothing to drain.
		_ = app.Close()
		return err
	}
	// A second signal during the drain finds the default action back, and ends the process.
	stop()

	deps.Readiness.beginShutdown()
	deps.Logger.Info("shutting down", "drain", deps.DrainDelay.String())
	time.Sleep(deps.DrainDelay)

	shutdown, cancel := context.WithTimeout(context.Background(), deps.ShutdownTimeout)
	defer cancel()
	err = errors.Join(app.Shutdown(shutdown), probes.server.Shutdown(shutdown))
	if err != nil {
		_ = app.Close()
	}
	return err
}

// internalPort is the port of the probes and the metrics. It is served with the app's, or before it while the database is awaited, so
// that a platform that waits is not taken for one that hangs.
type internalPort struct {
	server  *http.Server
	given   net.Listener
	address string
	// served is told when the port stops being served.
	served chan<- error

	listener net.Listener
	serving  bool
}

func (p *internalPort) bind() (err error) {
	if p.listener == nil {
		p.listener, err = bind(p.given, p.address)
	}
	return err
}

func (p *internalPort) serve() {
	if p.serving {
		return
	}
	p.serving = true
	go func() { p.served <- p.server.Serve(p.listener) }()
}

func (p *internalPort) close() {
	_ = p.server.Close()
	if p.listener != nil {
		_ = p.listener.Close()
	}
}

// openDatabase connects to the database, and waits for one that does not answer for as long as the settings say: a failover ends, and a
// database that restarts with the platform comes back. One that answers and refuses the platform is not waited for. The log says that it
// waits, with what the try was told, at the first and then every tenth try's time.
func openDatabase(ctx context.Context, cfg config.Config, deps Deps, probes *internalPort) (*store.Store, error) {
	began := time.Now()
	var said time.Time
	for {
		database, err := deps.Open(ctx)
		waited := time.Since(began)
		if err == nil {
			if !said.IsZero() {
				deps.Logger.Info("the database answered", "after", waited.Round(time.Millisecond).String())
			}
			return database, nil
		}
		if ctx.Err() != nil || !errors.Is(err, store.ErrNoAnswer) || cfg.DatabaseWait == 0 {
			return nil, err
		}
		if waited >= cfg.DatabaseWait {
			return nil, fmt.Errorf("waited %s: %w", config.ShortDuration(cfg.DatabaseWait), err)
		}
		if said.IsZero() {
			deps.Readiness.Set(SourceDatabase, false, store.ErrNoAnswer.Error())
			deps.Readiness.Set(SourceStart, false, "the platform is starting")
			if err := probes.bind(); err != nil {
				return nil, err
			}
			probes.serve()
		}
		if time.Since(said) >= 10*deps.OpenEvery {
			said = time.Now()
			deps.Logger.Warn("waiting for the database", "waited", waited.Round(time.Second).String(), "most", config.ShortDuration(cfg.DatabaseWait), "cause", err.Error())
		}
		select {
		case <-ctx.Done():
		case <-time.After(min(deps.OpenEvery, cfg.DatabaseWait-waited)):
		}
	}
}

// keepRunning runs a task of the background, which returns when it is done or when ctx ends. One that panics is logged and begun again
// after every: nothing else recovers a goroutine of the server's own, so a panic there would end the process and every request it
// answers.
func keepRunning(ctx context.Context, logger *slog.Logger, every time.Duration, task string, run func()) {
	for panics(logger, task, run) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// panics runs the task, and says whether it ended with a panic, which it logs.
func panics(logger *slog.Logger, task string, run func()) (did bool) {
	defer func() {
		if v := recover(); v != nil {
			did = true
			logger.Error("a task of the platform's own failed, and is begun again", "task", task, "error", obs.Panicked(v).Error())
		}
	}()
	run()
	return false
}

// databaseStart is what the server found of its database before it bound a port.
type databaseStart struct {
	// ready and reason are what /readyz started from.
	ready  bool
	reason string
}

// prepareDatabase is what the server asks of its database before it binds a port:
// that the role it connects as is one the policies bind, whether it is fit to
// serve, which readiness starts from. With no store it asks nothing.
func prepareDatabase(ctx context.Context, deps Deps) (databaseStart, error) {
	if deps.Store == nil {
		return databaseStart{ready: true}, nil
	}
	if err := deps.Store.CheckRole(ctx); err != nil {
		return databaseStart{}, err
	}
	start := databaseStart{}
	var cause error
	start.ready, start.reason, cause = deps.Store.Ready(ctx)
	deps.Readiness.Set(SourceDatabase, start.ready, start.reason)
	if !start.ready {
		logNotReady(deps.Logger, start.reason, cause)
	}
	var name string
	err := deps.Store.WithOrgRead(ctx, func(q *db.Queries) error {
		organization, err := q.GetOrganization(ctx)
		name = organization.Name
		return err
	})
	if err != nil {
		return databaseStart{}, fmt.Errorf("reading the organization: %w", err)
	}
	deps.Logger.Info("organization", "name", name, "id", deps.Store.Org().String())
	return start, nil
}

// watchDatabase keeps /readyz in step with the database until ctx ends: it looks
// every ReadyEvery, and when the answer changes it tells readiness and the log.
// It says nothing while the answer stays, so that what else tells readiness
// something is not undone at each look. The last answer is kept in last.
func watchDatabase(ctx context.Context, deps Deps, last *databaseStart) {
	ticker := time.NewTicker(deps.ReadyEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		ready, reason, cause := deps.Store.Ready(ctx)
		if ctx.Err() != nil || (ready == last.ready && reason == last.reason) {
			continue
		}
		deps.Readiness.Set(SourceDatabase, ready, reason)
		if ready {
			deps.Logger.Info("the database is ready again")
		} else {
			logNotReady(deps.Logger, reason, cause)
		}
		last.ready, last.reason = ready, reason
	}
}

// logNotReady says why the database is not ready, with what the database said when
// a look failed: /readyz keeps to the kind of failure, and the log is where an
// operator learns which. The cause names a host, a user and a database, never a
// password.
func logNotReady(logger *slog.Logger, reason string, cause error) {
	if cause == nil {
		logger.Warn("the database is not ready", "reason", reason)
		return
	}
	logger.Warn("the database is not ready", "reason", reason, "cause", cause.Error())
}

func bind(given net.Listener, address string) (net.Listener, error) {
	if given != nil {
		return given, nil
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(context.Background(), "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", address, err)
	}
	return listener, nil
}

// keepTokenHouse deletes the submit tokens and the device sign-ins that ended more than an hour ago, at each housekeeping tick
// until ctx ends, and says so in the log when a pass fails: a token or a sign-in that ended is never found, so a pass that
// fails only leaves the rows for the next.
func keepTokenHouse(ctx context.Context, deps Deps) {
	ticker := time.NewTicker(deps.HousekeepEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		err := deps.Store.WithOrg(ctx, func(q *db.Queries) error {
			if err := tokens.Sweep(ctx, q, deps.Clock()); err != nil {
				return err
			}
			return device.Sweep(ctx, q, deps.Clock())
		})
		if err != nil && ctx.Err() == nil {
			deps.Logger.Warn("deleting the submit tokens and device sign-ins that ended failed", "error", err.Error())
		}
	}
}

// keepAuditChecked has the chain of the audit trail checked at the start and each day after, by whichever replica finds the check
// due at its housekeeping tick, until ctx ends. The metrics of every replica say what the last check found, and the log of the
// one that made it says a chain that is broken. Nothing stops: the trail takes the acts that follow, since refusing them would
// let whoever broke it stop the platform.
func keepAuditChecked(ctx context.Context, deps Deps) {
	ticker := time.NewTicker(deps.HousekeepEvery)
	defer ticker.Stop()
	for {
		check, made, err := audit.CheckChain(ctx, deps.Store, deps.Clock())
		if err != nil && ctx.Err() == nil {
			deps.Logger.Warn("checking the audit trail failed: it is tried again at the next pass", "error", err.Error())
		}
		if made && check.Holds {
			deps.Logger.Info("the audit trail's chain holds", "entries", check.Entries)
		}
		if made && !check.Holds {
			deps.Logger.Error("the audit trail's chain is broken", "entry", check.BrokenAt, "why", check.Why)
		}
		if check != nil {
			deps.Metrics.AuditChecked(check.At, check.Holds)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// readPending reads what was stored unread for a release the platform now holds, under the cap the
// platform has now, at once and then at each housekeeping tick until ctx ends, and says so in the log:
// how it went, never a word of a result. A run uploaded to a server that did not hold its release, as
// one of the last version is during a rolling update, is so read by one that does.
func readPending(ctx context.Context, cfg config.Config, deps Deps) {
	ctx = obs.WithRequest(ctx, "", deps.Logger)
	ticker := time.NewTicker(deps.HousekeepEvery)
	defer ticker.Stop()
	for {
		if err := ingest.ReadPending(ctx, ingestDeps(cfg, deps)); err != nil && ctx.Err() == nil {
			deps.Logger.Warn("reading the results stored unread failed: the runs it did not reach are read at the next pass", "error", err.Error())
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
