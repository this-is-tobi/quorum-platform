// Package server runs the platform's two listeners: the app's port, whose
// routes all come from the registry and go through the middleware, and the
// internal port, which serves the probes and the metrics and is never routed.
package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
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
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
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
	// Registry holds routes served besides the platform's own: the server adds
	// its own routes to a copy, and never changes this one.
	Registry *routes.Registry
	// Check decides, before a handler runs, whether the request may reach it.
	// Default: a route that is public is served and any other is refused as
	// needing a sign-in, so a route nobody can check fails closed.
	Check func(*http.Request, routes.Route) error
	// Version is the build's version, which GET /v1/config reports.
	Version string
	// Web answers the shell and the assets, which every GET the registry holds no
	// other route for reaches. Default: none, so that a test of the middleware sees
	// the routes it registered alone; Run serves the app embedded in the binary.
	Web http.Handler
	// Clock is the time the TLS pair's recheck and the policy reports' allowance
	// are measured by. Default: time.Now.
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
	if d.DrainDelay == 0 {
		d.DrainDelay = 5 * time.Second
	}
	if d.ShutdownTimeout == 0 {
		d.ShutdownTimeout = 20 * time.Second
	}
	return d
}

// Readiness is what /readyz answers. The zero value is ready. Whatever can make
// the platform unfit to serve, the database, the schema, the identity provider,
// reports it with Set; the shutdown overrides all of them, and nothing brings
// readiness back once it has begun.
type Readiness struct {
	mu       sync.Mutex
	notReady bool
	reason   string
	draining bool
}

// Set says whether the platform is fit to serve and, when it is not, why, in the
// words /readyz shows after "not ready: ".
func (r *Readiness) Set(ready bool, reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notReady, r.reason = !ready, reason
}

func (r *Readiness) beginShutdown() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.draining = true
}

func (r *Readiness) status() (ready bool, reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.draining:
		return false, "shutting down"
	case r.notReady:
		return false, r.reason
	}
	return true, ""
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
	api.RegisterConfig(a, reg, cfg, deps.Version)
	api.RegisterCSPReports(a, reg, deps.Metrics, deps.Clock)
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
// registry's check is the server's own, which the platform's authorization
// replaces through Deps.Check.
func Handler(cfg config.Config, deps Deps) http.Handler {
	deps = deps.withDefaults()
	reg, _ := Build(cfg, deps)
	check := func(r *http.Request, route routes.Route) error {
		noteRoute(r, route)
		if deps.Check != nil {
			return deps.Check(r, route)
		}
		if route.Permission == routes.Public {
			return nil
		}
		return problem.New(http.StatusUnauthorized, "auth.required", "Sign in first.")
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
// load before it binds anything, as a config.Problem; it then logs its choices.
//
// On the signal, /readyz turns 503 at once, and the server goes on answering for
// the drain delay so that whatever routes to the pod stops; then both listeners
// close and requests in flight have the shutdown timeout to finish.
func Run(ctx context.Context, cfg config.Config, deps Deps) error {
	deps = deps.withDefaults()
	if deps.Web == nil {
		app, err := web.New(web.Dist(), web.Policy{ReportOnly: cfg.CSPReportOnly})
		if err != nil {
			return err
		}
		deps.Web = app
	}
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, os.Interrupt)
	defer stop()

	app := &http.Server{
		Handler:           Handler(cfg, deps),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(deps.Logger.Handler(), slog.LevelWarn),
	}
	var leaf *x509.Certificate
	if cfg.TLSCertFile != "" {
		certs, err := loadCertificates(cfg, deps.Clock, deps.Logger)
		if err != nil {
			return err
		}
		leaf = certs.leaf()
		app.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: certs.GetCertificate}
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
	logChoices(deps.Logger, cfg, leaf)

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

// certificates is the TLS pair the app's port serves. cert-manager rotates the
// files in place, so it is read again when they change, looked for at most once
// a minute: a handshake costs no file read, and a new certificate is served within the minute.
// A pair that does not load, as when the certificate has arrived and its key has
// not, leaves the one that worked in place and is tried again at the next check.
type certificates struct {
	certFile, keyFile string
	now               func() time.Time
	logger            *slog.Logger

	mu              sync.Mutex
	current         *tls.Certificate
	certPEM, keyPEM []byte
	checked         time.Time
}

const recheckEvery = time.Minute

func loadCertificates(cfg config.Config, now func() time.Time, logger *slog.Logger) (*certificates, error) {
	c := &certificates{certFile: cfg.TLSCertFile, keyFile: cfg.TLSKeyFile, now: now, logger: logger}
	if err := c.load(); err != nil {
		return nil, err
	}
	c.checked = now()
	return c, nil
}

// load reads the pair and, when it differs from what is served, swaps it in.
func (c *certificates) load() error {
	certPEM, err := os.ReadFile(c.certFile)
	if err != nil {
		return config.Problem{Variable: "QUORUM_PLATFORM_TLS_CERT_FILE", What: err.Error(), Fix: "mount the certificate there, or correct the path"}
	}
	keyPEM, err := os.ReadFile(c.keyFile)
	if err != nil {
		return config.Problem{Variable: "QUORUM_PLATFORM_TLS_KEY_FILE", What: err.Error(), Fix: "mount the key there, or correct the path"}
	}
	if c.current != nil && bytes.Equal(certPEM, c.certPEM) && bytes.Equal(keyPEM, c.keyPEM) {
		return nil
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return config.Problem{
			Variable: "QUORUM_PLATFORM_TLS_CERT_FILE",
			What:     "the certificate and the key in " + "QUORUM_PLATFORM_TLS_KEY_FILE" + " do not form a pair: " + err.Error(),
			Fix:      "give both files the certificate and the key it was issued for",
		}
	}
	c.current, c.certPEM, c.keyPEM = &pair, certPEM, keyPEM
	return nil
}

func (c *certificates) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if now := c.now(); now.Sub(c.checked) >= recheckEvery {
		c.checked = now
		if err := c.load(); err != nil {
			c.logger.Warn("the TLS certificate was not reloaded: the one that worked is still served", "error", err.Error())
		}
	}
	return c.current, nil
}

func (c *certificates) leaf() *x509.Certificate {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.current.Leaf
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
func logChoices(logger *slog.Logger, cfg config.Config, leaf *x509.Certificate) {
	choices := []struct{ name, line string }{
		{"role", cfg.Role},
		{"address", fmt.Sprintf("the app on %s, opened at %s; probes and metrics on %s, never routed", cfg.Listen, cfg.PublicURL, cfg.InternalListen)},
		{"transport", TransportLine(cfg, leaf)},
		{"storage", storageLine(cfg)},
	}
	for _, c := range choices {
		logger.Info("choice", "name", c.name, "line", c.line)
	}
}
