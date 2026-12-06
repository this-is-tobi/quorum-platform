package obs_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	dto "github.com/prometheus/client_model/go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

func localConfig() config.Config {
	return config.Config{
		Listen:         "127.0.0.1:8080",
		InternalListen: "127.0.0.1:9090",
		PublicURL:      &url.URL{Scheme: "http", Host: "localhost:8080"},
		Role:           "api",
	}
}

// requestCounts is every sample of the request counter, keyed by its labels as
// route, method and code.
func requestCounts(t *testing.T, metrics *obs.Metrics) map[[3]string]float64 {
	t.Helper()
	families, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	counts := map[[3]string]float64{}
	for _, family := range families {
		if family.GetName() != "quorum_platform_http_requests_total" {
			continue
		}
		for _, sample := range family.GetMetric() {
			labels := labelsOf(sample)
			counts[[3]string{labels["route"], labels["method"], labels["code"]}] = sample.GetCounter().GetValue()
		}
	}
	return counts
}

func labelsOf(sample *dto.Metric) map[string]string {
	labels := map[string]string{}
	for _, pair := range sample.GetLabel() {
		labels[pair.GetName()] = pair.GetValue()
	}
	return labels
}

func TestRequestMetricsUseTheRoutesPatternNeverItsPath(t *testing.T) {
	metrics := obs.NewMetrics()
	var reg routes.Registry
	reg.Add(routes.Route{
		Method: "GET", Pattern: "/v1/examples/{example}/things/{thing}", Permission: routes.Public,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, r.PathValue("run")) }),
	})
	handler := server.Handler(localConfig(), server.Deps{Registry: &reg, Metrics: metrics})

	for _, target := range []string{"/v1/examples/acme/things/3", "/v1/examples/acme/things/4", "/v1/projects/secret-slug/other"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "http://localhost:8080"+target, nil))
	}
	purge := httptest.NewRequest("PURGE", "http://localhost:8080/anything", nil)
	purge.Header.Set("X-Quorum-Platform", "1")
	handler.ServeHTTP(httptest.NewRecorder(), purge)

	counts := requestCounts(t, metrics)
	const pattern = "GET /v1/examples/{example}/things/{thing}"
	if got := counts[[3]string{pattern, "GET", "200"}]; got != 2 {
		t.Errorf("counted %v under %q, want 2 (counts %v)", got, pattern, counts)
	}
	if got := counts[[3]string{"unmatched", "GET", "404"}]; got != 1 {
		t.Errorf("counted %v under unmatched, want 1 (counts %v)", got, counts)
	}
	if got := counts[[3]string{"unmatched", "OTHER", "404"}]; got != 1 {
		t.Errorf("counted %v for an odd method, want 1 under OTHER: a method is a closed set (counts %v)", got, counts)
	}

	families, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		for _, sample := range family.GetMetric() {
			for name, value := range labelsOf(sample) {
				if strings.Contains(value, "acme") || strings.Contains(value, "secret-slug") || strings.Contains(value, "PURGE") {
					t.Errorf("%s has the label %s=%q, which holds a path or a method the client chose", family.GetName(), name, value)
				}
			}
		}
	}
}

func TestMetricsAreSeenOnTheirOwnFamiliesAndTheRuntimeOnes(t *testing.T) {
	metrics := obs.NewMetrics()
	metrics.ObserveRequest("GET /x", "GET", 200, 0)
	metrics.Uploads.WithLabelValues("read").Inc()
	metrics.Decisions.WithLabelValues("judgement").Inc()
	metrics.CSPReports.WithLabelValues("script-src").Inc()
	metrics.IngestSeconds.Observe(0.5)

	families, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, family := range families {
		seen[family.GetName()] = true
	}
	for _, name := range []string{
		"quorum_platform_http_requests_total", "quorum_platform_http_request_seconds", "quorum_platform_uploads_total",
		"quorum_platform_ingest_seconds", "quorum_platform_decisions_total", "quorum_platform_csp_reports_total",
		"go_goroutines", "process_open_fds",
	} {
		if !seen[name] {
			t.Errorf("no family %s: has %v", name, seen)
		}
	}
}

func TestTracesAreExportedOnlyWhenAnEndpointIsSet(t *testing.T) {
	var posts atomic.Int32
	var path atomic.Value
	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		posts.Add(1)
		path.Store(r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(collector.Close)
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	// traceOnce starts the tracing as run does, with the lookup it is given, and says
	// whether a span recorded.
	traceOnce := func(t *testing.T, env func(string) (string, bool)) bool {
		t.Helper()
		ctx := context.Background()
		shutdown, err := obs.Tracing(ctx, env)
		if err != nil {
			t.Fatal(err)
		}
		_, span := otel.Tracer("test").Start(ctx, "a span")
		recording := span.IsRecording()
		span.End()
		if err := shutdown(ctx); err != nil {
			t.Fatal(err)
		}
		return recording
	}

	t.Run("no endpoint", func(t *testing.T) {
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")

		if traceOnce(t, os.LookupEnv) {
			t.Error("a span is recording with no endpoint set")
		}
		if got := posts.Load(); got != 0 {
			t.Errorf("%d requests reached the collector, want none", got)
		}
	})

	// A developer's shell may hold an endpoint, and a test that hands the server an
	// environment of its own must not reach it: the lookup it is given decides.
	t.Run("an endpoint in the process, none in the lookup", func(t *testing.T) {
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
		t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", collector.URL)
		lookups := map[string]func(string) (string, bool){
			"nothing set":      func(string) (string, bool) { return "", false },
			"an empty setting": func(string) (string, bool) { return "", true },
		}

		for name, lookup := range lookups {
			if traceOnce(t, lookup) {
				t.Errorf("a span is recording, though the lookup has %s", name)
			}
		}
		if got := posts.Load(); got != 0 {
			t.Errorf("%d requests reached the collector, want none: the process's own environment was read", got)
		}
	})

	t.Run("an endpoint", func(t *testing.T) {
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)

		if !traceOnce(t, os.LookupEnv) {
			t.Error("no span is recording with an endpoint set")
		}
		if got := posts.Load(); got == 0 {
			t.Fatal("no request reached the collector, want the spans exported")
		}
		if got := path.Load(); got != "/v1/traces" {
			t.Errorf("the collector was posted to %v, want /v1/traces", got)
		}
	})
}

func TestLoggerFollowsTheConfiguredFormatAndLevel(t *testing.T) {
	cases := []struct {
		name    string
		cfg     config.Config
		wantHas []string
		wantNot []string
	}{
		{"json at info by default", config.Config{}, []string{`"msg":"seen"`, `"level":"INFO"`}, []string{"hidden"}},
		{"text at debug", config.Config{LogFormat: "text", LogLevel: "debug"}, []string{"msg=seen", "msg=hidden"}, []string{`"msg"`}},
		{"json at warn", config.Config{LogFormat: "json", LogLevel: "warn"}, nil, []string{"seen", "hidden"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			logger := obs.Logger(tc.cfg, &out)

			logger.Debug("hidden")
			logger.Info("seen")

			for _, want := range tc.wantHas {
				if !strings.Contains(out.String(), want) {
					t.Errorf("output %q lacks %q", out.String(), want)
				}
			}
			for _, not := range tc.wantNot {
				if strings.Contains(out.String(), not) {
					t.Errorf("output %q holds %q", out.String(), not)
				}
			}
		})
	}
}

// requestOf is the context of a request whose log is out, and whose own context is done once cancel runs.
func requestOf(out io.Writer) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	return obs.WithRequest(ctx, "req-7", obs.Logger(config.Config{}, out)), cancel
}

func TestARequestItsClientAbandonedIsA499AndAnInfoLine(t *testing.T) {
	var out bytes.Buffer
	ctx, cancel := requestOf(&out)
	cancel()

	p := obs.Failure(ctx, fmt.Errorf("reading the queue: %w", context.Canceled))

	if p.Status != 499 || p.Code != "request.abandoned" || p.Title != "The request was abandoned by its client." {
		t.Errorf("the problem is %+v, want 499 request.abandoned", p)
	}
	for _, want := range []string{`"level":"INFO"`, `"msg":"a request was abandoned by its client"`, `"id":"req-7"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the log %q lacks %s", out.String(), want)
		}
	}
	if strings.Contains(out.String(), `"level":"ERROR"`) {
		t.Errorf("the log %q holds an ERROR line", out.String())
	}
}

func TestAFailureThatNoClientCausedStaysAnInternalError(t *testing.T) {
	cases := []struct {
		name     string
		canceled bool
		problem  func(context.Context) error
	}{
		{"a deadline, the request's context done", true, func(ctx context.Context) error {
			return obs.Failure(ctx, fmt.Errorf("reading the queue: %w", context.DeadlineExceeded))
		}},
		{"a canceled cause while the request's context is alive", false, func(ctx context.Context) error {
			return obs.Failure(ctx, fmt.Errorf("reading the queue: %w", context.Canceled))
		}},
		{"a panic, which the recovery answers as an internal error whatever its context", true, func(ctx context.Context) error {
			return obs.InternalError(ctx, fmt.Errorf("panic: %w", context.Canceled))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			ctx, cancel := requestOf(&out)
			defer cancel()
			if tc.canceled {
				cancel()
			}

			err := tc.problem(ctx)

			if p, ok := err.(interface{ GetStatus() int }); !ok || p.GetStatus() != http.StatusInternalServerError {
				t.Errorf("the problem is %v, want a 500", err)
			}
			if !strings.Contains(out.String(), `"level":"ERROR"`) || !strings.Contains(out.String(), `"msg":"internal error"`) {
				t.Errorf("the log %q lacks the ERROR line of an internal error", out.String())
			}
		})
	}
}
