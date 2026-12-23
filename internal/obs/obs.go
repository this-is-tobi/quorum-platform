// Package obs is how the platform is watched: its logs, its metrics and its
// traces, and the request id that ties a response to the log line that explains it.
//
// Nothing here is given a body, a cookie, a token or a query: a request is
// described by its method, the pattern of its route, its status and its time,
// and every metric label comes from a closed set.
package obs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

// Logger writes slog records to w, in the format and at the level the
// configuration chose: JSON at info by default.
func Logger(cfg config.Config, w io.Writer) *slog.Logger {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	options := &slog.HandlerOptions{Level: level}
	if cfg.LogFormat == "text" {
		return slog.New(slog.NewTextHandler(w, options))
	}
	return slog.New(slog.NewJSONHandler(w, options))
}

type requestKey struct{}

type request struct {
	id     string
	logger *slog.Logger
}

// WithRequest carries a request's id and its logger down its context.
func WithRequest(ctx context.Context, id string, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, requestKey{}, request{id: id, logger: logger})
}

// RequestID is the id of the request ctx belongs to, "" outside one.
func RequestID(ctx context.Context) string {
	r, _ := ctx.Value(requestKey{}).(request)
	return r.id
}

// Log is the logger of the request ctx belongs to, slog's default outside one.
func Log(ctx context.Context) *slog.Logger {
	if r, ok := ctx.Value(requestKey{}).(request); ok && r.logger != nil {
		return r.logger
	}
	return slog.Default()
}

// InternalError logs a failure's cause, under the request's id, and returns the
// problem the response carries instead: one that names the request and nothing
// of the cause, which names the platform's inside. The cause is the error as the
// database, the network or Go word it, in the platform's wrapping: a host and its
// port, the database's user and name, a table, a column or a constraint, a
// project's slug, a run's number or a release, and for a panic the value it was
// given and the stack. It holds no password, since the database's URL cannot
// carry one and pgx's connection error leaves it out, and none of the values
// PostgreSQL reports of a row, which are in the error's detail that pgx's message
// does not print.
func InternalError(ctx context.Context, cause error) *problem.Problem {
	id := RequestID(ctx)
	Log(ctx).Error("internal error", "id", id, "error", cause)
	return problem.Internal(id)
}

// Panicked is the cause of a failure that was a panic: the value it was given and the stack. It is called where the panic is recovered.
func Panicked(value any) error { return fmt.Errorf("panic: %v\n%s", value, debug.Stack()) }

// Failure is the problem a request that failed on the platform's side answers with (PF87). A request its client
// abandoned, whose cause is context.Canceled while its own context is done, is no failure of the platform's: it
// is logged at INFO under its id and answered 499 `request.abandoned`, which its log line and its count carry, so
// that an alert on ERROR lines or on 5xx is not woken by a person moving on. Any other cause, a deadline or a
// cancellation the request's context did not see, is an internal error.
func Failure(ctx context.Context, cause error) *problem.Problem {
	if !errors.Is(cause, context.Canceled) || ctx.Err() == nil {
		return InternalError(ctx, cause)
	}
	id := RequestID(ctx)
	Log(ctx).Info("a request was abandoned by its client", "id", id)
	return problem.New(StatusAbandoned, "request.abandoned", "The request was abandoned by its client.")
}

// StatusAbandoned is the status of a request its client abandoned: 499, as operators know it, since HTTP has none.
const StatusAbandoned = 499

// Metrics are the platform's counters, on a registry of their own that the
// internal port serves. Every label is drawn from a closed set: a route's
// pattern, a method of HTTP's, a status code, and the few words the platform
// names itself.
type Metrics struct {
	Registry *prometheus.Registry

	// Uploads counts results received, by outcome.
	Uploads *prometheus.CounterVec
	// IngestSeconds is how long reading one result took.
	IngestSeconds prometheus.Histogram
	// Decisions counts triage decisions, by axis.
	Decisions *prometheus.CounterVec
	// CSPReports counts the browser's policy reports, by the directive violated.
	CSPReports *prometheus.CounterVec

	auditBroken  prometheus.Gauge
	auditChecked prometheus.Gauge
	requests     *prometheus.CounterVec
	seconds      *prometheus.HistogramVec
	// cspSeen is how many policy reports came since the metrics were made, which the platform page says.
	cspSeen atomic.Int64
}

// CountCSPReport counts a policy report by the directive it names, and in the total since the start that the
// platform page says.
func (m *Metrics) CountCSPReport(directive string) {
	m.CSPReports.WithLabelValues(directive).Inc()
	m.cspSeen.Add(1)
}

// CSPReportCount is how many policy reports were counted since the metrics were made.
func (m *Metrics) CSPReportCount() int { return int(m.cspSeen.Load()) }

// AuditChecked says what the last check of the audit trail's chain found, and when it was made.
func (m *Metrics) AuditChecked(at time.Time, holds bool) {
	broken := 1.0
	if holds {
		broken = 0
	}
	m.auditBroken.Set(broken)
	m.auditChecked.Set(float64(at.Unix()))
}

// NewMetrics makes the counters of Decision 9, with the Go runtime's and the
// process's collectors beside them.
func NewMetrics() *Metrics {
	const namespace = "quorum_platform"
	m := &Metrics{
		Registry: prometheus.NewRegistry(),
		Uploads: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace, Name: "uploads_total", Help: "Results received, by outcome.",
		}, []string{"outcome"}),
		IngestSeconds: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: namespace, Name: "ingest_seconds", Help: "Time to read one result.",
			Buckets: prometheus.ExponentialBuckets(0.05, 2, 10),
		}),
		Decisions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace, Name: "decisions_total", Help: "Triage decisions, by axis.",
		}, []string{"axis"}),
		CSPReports: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace, Name: "csp_reports_total", Help: "Content security policy reports, by the directive violated.",
		}, []string{"directive"}),
		auditBroken: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: namespace, Name: "audit_chain_broken", Help: "1 when the last check of the audit trail's chain found it broken, 0 when it held or before the first.",
		}),
		auditChecked: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: namespace, Name: "audit_checked_timestamp_seconds", Help: "When the audit trail's chain was last checked, 0 before the first check.",
		}),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace, Name: "http_requests_total", Help: "Requests answered, by the route's pattern, the method and the status.",
		}, []string{"route", "method", "code"}),
		seconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace, Name: "http_request_seconds", Help: "Time to answer a request, by the route's pattern.",
			Buckets: prometheus.DefBuckets,
		}, []string{"route"}),
	}
	m.Registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.Uploads, m.IngestSeconds, m.Decisions, m.CSPReports, m.auditBroken, m.auditChecked, m.requests, m.seconds,
	)
	return m
}

var knownMethods = map[string]bool{
	"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "OPTIONS": true, "TRACE": true, "CONNECT": true,
}

// Method is a request's method as a label or a log field may hold it: HTTP's
// own, or OTHER, since a client chooses a method and a label must not be its.
func Method(method string) string {
	if knownMethods[method] {
		return method
	}
	return "OTHER"
}

// ObserveRequest counts one answered request. route is the pattern the request
// matched, or "unmatched".
func (m *Metrics) ObserveRequest(route, method string, status int, took time.Duration) {
	m.requests.WithLabelValues(route, Method(method), strconv.Itoa(status)).Inc()
	m.seconds.WithLabelValues(route).Observe(took.Seconds())
}

// Tracing sets up OpenTelemetry's traces, exported over OTLP/HTTP, when env
// names an endpoint (OTEL_EXPORTER_OTLP_ENDPOINT or its traces form), and does
// nothing otherwise: no exporter, no connection, spans that record nothing.
// env is the lookup the command was given, so a test that gives it none is
// never reached by whatever the process's own environment holds. The SDK reads
// the rest of its settings itself, from the process's environment, which is
// where a running server's lookup looks too.
func Tracing(ctx context.Context, env func(string) (string, bool)) (shutdown func(context.Context) error, err error) {
	nothing := func(context.Context) error { return nil }
	endpoint, _ := env("OTEL_EXPORTER_OTLP_ENDPOINT")
	tracesEndpoint, _ := env("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")
	if endpoint == "" && tracesEndpoint == "" {
		return nothing, nil
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nothing, err
	}
	provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter))
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return provider.Shutdown, nil
}
