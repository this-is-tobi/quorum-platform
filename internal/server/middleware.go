package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

// chain wraps the mux in what every request of the app's port goes through, the
// outermost first: the request's id, the security headers, the trace, the
// metrics and the log line, the recovery of a panic, the Host check, the refusal
// of a path that is no text, the state-change rule and the way to the request's
// session. The order is the point: the headers are on the answer to a request that
// is refused, a panic answered by the recovery is still counted and logged, the
// Host is checked before anything else decides what a path means, and a session is
// looked up only once a route that needs one asks for it.
func chain(mux http.Handler, cfg config.Config, deps Deps) http.Handler {
	h := authn.Middleware(deps.Sessions)(mux)
	h = stateChanges(h)
	h = textPaths(h)
	h = hostCheck(h, cfg)
	h = recovery(h)
	h = observe(h, deps)
	h = tracing(h)
	h = securityHeaders(h, cfg)
	return requestID(h, deps.Logger)
}

func requestID(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := make([]byte, 8)
		_, _ = rand.Read(raw)
		id := hex.EncodeToString(raw)
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(obs.WithRequest(r.Context(), id, logger)))
	})
}

// securityHeaders sets, before anything answers, the headers every response of
// the app carries, errors and refusals included. The policy is the one an API
// response needs, which blocks everything: the web app's shell replaces it with
// its own when it answers, and so may a handler whose response is cached.
//
// When people open the platform at an https address, every response asks the
// browser to reach it over https alone for a year, so a person who opened it once
// is never sent over http again, and the session's Secure cookie never meets a
// plaintext origin. On this machine's own names there is no such promise to make,
// over https either: a browser keeps it by host and not by port, so a year of it for
// localhost would force https on every port of the machine, the local mode's
// http://localhost:8080 included.
func securityHeaders(next http.Handler, cfg config.Config) http.Handler {
	hsts := cfg.PublicURL != nil && cfg.PublicURL.Scheme == "https" && !config.LoopbackHost(cfg.PublicURL.Hostname())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		if hsts {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

type originalRequestKey struct{}

// tracing wraps the request in a span, and shows the tracer a copy of the
// request with a person's data taken out: no client address, no user agent, no
// path and no query. otelhttp records all of those by default, and none is
// needed to know which route ran and how it ended. A trace parent a client sends
// is kept, as a link, so a gateway's trace can find ours. The handler under it
// is given the request as it came, with the span's context.
func tracing(next http.Handler) http.Handler {
	traced := otelhttp.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		original := r.Context().Value(originalRequestKey{}).(*http.Request)
		next.ServeHTTP(w, original.WithContext(r.Context()))
	}), "request", otelhttp.WithPublicEndpointFn(func(*http.Request) bool { return true }),
		otelhttp.WithSpanNameFormatter(func(string, *http.Request) string { return "unmatched" }))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), originalRequestKey{}, r)
		traced.ServeHTTP(w, scrubbed(r.WithContext(ctx)))
	})
}

func scrubbed(r *http.Request) *http.Request {
	s := new(http.Request)
	*s = *r
	s.RemoteAddr = ""
	url := *r.URL
	url.Path, url.RawPath, url.RawQuery = "", "", ""
	s.URL = &url
	s.Header = http.Header{}
	for _, name := range []string{"Traceparent", "Tracestate"} {
		if values := r.Header.Values(name); len(values) > 0 {
			s.Header[name] = values
		}
	}
	return s
}

type matchedKey struct{}

// matched is the route a request ended up at, written by the registry's check
// and read by what observes the request once it has been answered.
type matched struct{ pattern, path string }

// noteRoute names the route that matched, for the metrics, the log and the
// trace. It is called by the registry's check, the one place that knows the
// pattern and not the path.
func noteRoute(r *http.Request, route routes.Route) {
	if m, ok := r.Context().Value(matchedKey{}).(*matched); ok {
		m.pattern, m.path = route.Method+" "+route.Pattern, route.Pattern
	}
	span := trace.SpanFromContext(r.Context())
	span.SetName(route.Method + " " + route.Pattern)
	span.SetAttributes(attribute.String("http.route", route.Pattern))
}

// statusRecorder remembers the status an answer carries. It hands the
// response writer back through Unwrap, which http.ResponseController needs to
// reach the connection: Huma's body read deadline is set that way.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status, s.wroteHeader = code, true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(p)
}

func (s *statusRecorder) Flush() { _ = http.NewResponseController(s.ResponseWriter).Flush() }

func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

const unmatched = "unmatched"

// observe counts each request under its route's pattern and logs one line for
// it: the method, the pattern, the status, the time and the id. Never the path,
// the query, a header, a cookie or a body, which this function is never given.
func observe(next http.Handler, deps Deps) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		m := &matched{pattern: unmatched}
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(recorder, r.WithContext(context.WithValue(r.Context(), matchedKey{}, m)))

		took := time.Since(start)
		deps.Metrics.ObserveRequest(m.pattern, r.Method, recorder.status, took)
		deps.Logger.Info("request",
			"method", obs.Method(r.Method), "route", m.pattern, "status", recorder.status,
			"duration_ms", took.Milliseconds(), "id", obs.RequestID(r.Context()))
	})
}

// recovery answers a panic of a handler with the internal problem, and logs the
// cause and the stack under the request's id. A handler that aborts on purpose
// is left to net/http.
func recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				problem.Write(w, obs.InternalError(r.Context(), fmt.Errorf("panic: %v\n%s", v, debug.Stack())))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// hostCheck refuses a request whose Host is not the one the platform is opened
// at, so a name that DNS rebinding points at the platform finds no API. In the
// OIDC mode that is the public URL's host; in the local mode, the loopback names
// with the public URL's port.
func hostCheck(next http.Handler, cfg config.Config) http.Handler {
	allowed := allowedHosts(cfg)
	scheme := ""
	if cfg.PublicURL != nil {
		scheme = cfg.PublicURL.Scheme
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[canonicalHost(r.Host, scheme)] {
			problem.Write(w, problem.New(http.StatusMisdirectedRequest, "request.wrong-host", "This address is not the platform's."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// textPaths refuses a path that, decoded, is no text: one that is not UTF-8 or holds
// U+0000. No route holds one, and a handler that read a project's slug from it would
// hand PostgreSQL what it refuses as text, which answers 500. One guard holds for
// every parameter a path carries, those of the routes to come included.
func textPaths(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !utf8.ValidString(r.URL.Path) || strings.IndexByte(r.URL.Path, 0) >= 0 {
			problem.Write(w, routes.NotFound())
			return
		}
		next.ServeHTTP(w, r)
	})
}

// allowedHosts is empty when the configuration names no public URL, which
// refuses everything: a server that does not know its own name serves nobody.
func allowedHosts(cfg config.Config) map[string]bool {
	allowed := map[string]bool{}
	if cfg.PublicURL == nil {
		return allowed
	}
	scheme := cfg.PublicURL.Scheme
	if cfg.OIDC != nil {
		allowed[canonicalHost(cfg.PublicURL.Host, scheme)] = true
		return allowed
	}
	for _, name := range config.LocalNames() {
		if port := cfg.PublicURL.Port(); port != "" {
			name += ":" + port
		}
		allowed[canonicalHost(name, scheme)] = true
	}
	return allowed
}

// canonicalHost lower-cases a Host and drops the port its scheme implies, so
// that a browser's omission of it matches the public URL's spelling.
func canonicalHost(host, scheme string) string {
	host = strings.ToLower(host)
	switch scheme {
	case "http":
		return strings.TrimSuffix(host, ":80")
	case "https":
		return strings.TrimSuffix(host, ":443")
	}
	return host
}

// exemptFromStateRule are the paths a POST may reach with neither the custom header
// nor a same-origin fetch: the browser sends the policy's reports itself, from
// whichever context broke the policy, and the sign-in's callback is a navigation.
var exemptFromStateRule = map[string]bool{
	"/v1/csp-reports": true,
	"/auth/callback":  true,
}

// stateChanges refuses a request that changes something unless it is one the
// platform's own page made: it carries X-Quorum-Platform: 1, which a cross-site
// form cannot add and a cross-site fetch cannot add without a preflight the
// platform never answers, and, where the browser sends fetch metadata, it says
// same-origin. A GET or a HEAD changes nothing and asks for neither.
func stateChanges(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !exemptFromStateRule[r.URL.Path] && !fromOwnPage(r) {
			problem.Write(w, problem.New(http.StatusForbidden, "request.cross-site", "This request did not come from the platform's own page."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func fromOwnPage(r *http.Request) bool {
	if r.Header.Get("X-Quorum-Platform") != "1" {
		return false
	}
	site := r.Header.Values("Sec-Fetch-Site")
	return len(site) == 0 || (len(site) == 1 && site[0] == "same-origin")
}
