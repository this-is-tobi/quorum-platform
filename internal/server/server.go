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

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/members"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/projects"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
	"github.com/this-is-tobi/quorum-platform/internal/web"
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
	// database. Default: none, so that a test of the middleware runs with no
	// database; serve always gives one.
	Store *store.Store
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
	// codes is deleted, and what was stored unread is read again. Default: 10 minutes.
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
	// Clock is the time the TLS pair's recheck and the policy reports' allowance
	// are measured by, and the time decisions are dated and expire by. Default: time.Now.
	Clock func() time.Time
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
	if d.Console == nil {
		d.Console = os.Stderr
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
	deps = deps.withDefaults()
	reg := &routes.Registry{}
	if deps.Registry != nil {
		for _, route := range deps.Registry.Routes() {
			reg.Add(route)
		}
	}
	a := api.New(reg, api.Version)
	first, last := deps.Contracts.Range()
	api.RegisterConfig(a, reg, cfg, deps.Version, api.QuorumRange{First: first, Last: last})
	api.RegisterCSPReports(a, reg, deps.Metrics, deps.Clock)
	authn.Register(a, reg, deps.Sessions)
	members.Register(a, reg, deps.Store, signInIssuer(cfg))
	projects.Register(a, reg, deps.Store)
	ingest.Register(a, reg, deps.Store, deps.Contracts, deps.Metrics, cfg.MaxResultBytes)
	triage.Register(a, reg, deps.Store, deps.Clock)
	findings.Register(a, reg, deps.Store, deps.Clock)
	addWeb(reg, deps.Web)
	return reg, a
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
	wireRoles(cfg, deps, checker)
	reg, _ := Build(cfg, deps)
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
// anything, each as a config.Problem; it then logs its choices. In the local mode it
// then prints the first one-time code on Deps.Console, never through the logger.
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

	var leaf *x509.Certificate
	var tlsConfig *tls.Config
	if cfg.TLSCertFile != "" {
		certs, err := loadCertificates(cfg, deps.Clock, deps.Logger)
		if err != nil {
			return err
		}
		leaf = certs.leaf()
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: certs.GetCertificate}
	}
	database, err := prepareDatabase(ctx, deps)
	if err != nil {
		return err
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
		ErrorLog:          slog.NewLogLogger(deps.Logger.Handler(), slog.LevelWarn),
	}
	internal := &http.Server{
		Handler:           internalHandler(deps),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          app.ErrorLog,
	}

	appListener, err := bind(deps.AppListener, cfg.Listen)
	if err != nil {
		return err
	}
	internalListener, err := bind(deps.InternalListener, cfg.InternalListen)
	if err != nil {
		_ = appListener.Close()
		return err
	}
	logChoices(deps.Logger, cfg, leaf, database.line, deps.Contracts)
	if local != nil {
		// The first code, on the console and never in the log, once the port it names is bound.
		if err := local.PrintCode(ctx); err != nil {
			_ = appListener.Close()
			_ = internalListener.Close()
			return fmt.Errorf("printing the first one-time code: %w", err)
		}
	}
	var background sync.WaitGroup
	backgroundCtx, stopBackground := context.WithCancel(ctx)
	defer func() {
		stopBackground()
		background.Wait()
	}()
	if deps.Store != nil {
		background.Go(func() { watchDatabase(backgroundCtx, deps, database) })
		// What was stored unread for a release the platform now holds is read in the background, so that
		// the probes and the sign-in never wait for a long list, and again at each housekeeping tick: a
		// failure leaves the runs unread for the next pass.
		background.Go(func() { readPending(backgroundCtx, cfg, deps) })
	}
	if deps.Sessions != nil {
		if issuerAway != nil {
			background.Go(func() { watchIssuer(backgroundCtx, deps, issuerAway) })
		}
		background.Go(func() {
			deps.Sessions.KeepHouse(backgroundCtx, deps.HousekeepEvery, func(err error) {
				deps.Logger.Warn("deleting the sessions, logins and codes that ended failed", "error", err.Error())
			})
		})
	}

	served := make(chan error, 2)
	go func() {
		if app.TLSConfig != nil {
			served <- app.ServeTLS(appListener, "", "")
			return
		}
		served <- app.Serve(appListener)
	}()
	go func() { served <- internal.Serve(internalListener) }()

	select {
	case <-ctx.Done():
	case err := <-served:
		// A listener failed on its own: there is nothing to drain.
		_ = app.Close()
		_ = internal.Close()
		return err
	}
	// A second signal during the drain finds the default action back, and ends the process.
	stop()

	deps.Readiness.beginShutdown()
	deps.Logger.Info("shutting down", "drain", deps.DrainDelay.String())
	time.Sleep(deps.DrainDelay)

	shutdown, cancel := context.WithTimeout(context.Background(), deps.ShutdownTimeout)
	defer cancel()
	err = errors.Join(app.Shutdown(shutdown), internal.Shutdown(shutdown))
	if err != nil {
		_ = app.Close()
		_ = internal.Close()
	}
	return err
}

// databaseStart is what the server found of its database before it bound a port.
type databaseStart struct {
	// line is what to say of the connection, empty with no store.
	line string
	// ready and reason are what /readyz started from.
	ready  bool
	reason string
}

// prepareDatabase is what the server asks of its database before it binds a port:
// that the role it connects as is one the policies bind, whether it is fit to
// serve, which readiness starts from, and what to say of the connection. With no
// store it asks nothing.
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
	line, err := deps.Store.DatabaseLine(ctx)
	if err != nil {
		return databaseStart{}, fmt.Errorf("the database did not answer: %w", err)
	}
	start.line = line
	var name string
	err = deps.Store.WithOrgRead(ctx, func(q *db.Queries) error {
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
// something is not undone at each look.
func watchDatabase(ctx context.Context, deps Deps, last databaseStart) {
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

// TransportLine says how the hop to the pod is served, one of three states: with a
// pair, TLS and for whom; with none, either that TLS ends in front of the
// platform, which is allowed and said, or that the listener is the loopback.
func TransportLine(cfg config.Config, leaf *x509.Certificate) string {
	switch {
	case leaf != nil:
		name := leaf.Subject.CommonName
		if len(leaf.DNSNames) > 0 {
			name = leaf.DNSNames[0]
		}
		return "TLS to the pod, certificate for " + name + ", expires " + leaf.NotAfter.UTC().Format("2006-01-02")
	case config.LoopbackAddress(cfg.Listen) || cfg.LocalPublishedOnLoopback:
		return "plaintext on this machine's loopback"
	default:
		return "TLS ends in front of the platform: the hop to the pod is plaintext"
	}
}

// signInLine says how people sign in. The issuer's host names the provider: the
// platform cannot know which product it is. The local mode's line names its cookie's
// difference, since a browser that refuses the cookie is a person who cannot sign in.
func signInLine(cfg config.Config) string {
	if cfg.OIDC == nil {
		return "a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix"
	}
	return fmt.Sprintf("the identity provider at %s, a confidential client with PKCE S256; sessions end after %s idle and %s at most",
		cfg.OIDC.IssuerHost(), config.ShortDuration(cfg.SessionIdle), config.ShortDuration(cfg.SessionMax))
}

// quorumLine says which releases of quorum the platform reads, and what it does with the others.
func quorumLine(held *contracts.Contracts) string {
	first, last := held.Range()
	if first == "" {
		return "reads no release of quorum: every result is stored, not read"
	}
	n := len(held.Versions())
	noun := "releases"
	if n == 1 {
		noun = "release"
	}
	return fmt.Sprintf("reads results of quorum %s to %s (%d %s held); a newer one is stored, not read, until the platform is updated", first, last, n, noun)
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
		if err := ingest.ReadPending(ctx, deps.Store, deps.Contracts, cfg.MaxResultBytes); err != nil && ctx.Err() == nil {
			deps.Logger.Warn("reading the results stored unread failed: the runs it did not reach are read at the next pass", "error", err.Error())
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func storageLine(cfg config.Config) string {
	switch {
	case cfg.StorageEncrypted == nil:
		return "the volume's encryption is not stated: set QUORUM_PLATFORM_STORAGE_ENCRYPTED (the chart's config.storageEncrypted)"
	case *cfg.StorageEncrypted:
		return "encrypted at rest, as the deployer states"
	default:
		return "not encrypted at rest, as the deployer states"
	}
}

// logChoices says what the platform chose, one record each, as the start of a
// run: what a person reads to know how this one is set up.
func logChoices(logger *slog.Logger, cfg config.Config, leaf *x509.Certificate, databaseLine string, held *contracts.Contracts) {
	choices := []struct{ name, line string }{
		{"role", cfg.Role},
		{"address", fmt.Sprintf("the app on %s, opened at %s; probes and metrics on %s, never routed", cfg.Listen, cfg.PublicURL, cfg.InternalListen)},
		{"sign-in", signInLine(cfg)},
		{"transport", TransportLine(cfg, leaf)},
		{"database", databaseLine},
		{"storage", storageLine(cfg)},
		{"quorum", quorumLine(held)},
	}
	for _, c := range choices {
		if c.line == "" {
			continue
		}
		logger.Info("choice", "name", c.name, "line", c.line)
	}
}
