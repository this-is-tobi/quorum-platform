package api_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

const reportsOrigin = "http://localhost:8080"

func reportsConfig() config.Config {
	return config.Config{
		Listen:         "127.0.0.1:8080",
		InternalListen: "127.0.0.1:9090",
		PublicURL:      &url.URL{Scheme: "http", Host: "localhost:8080"},
		Role:           "api",
	}
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newClock() *clock { return &clock{now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)} }

func postReport(h http.Handler, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, reportsOrigin+"/v1/csp-reports", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	// A browser sends no X-Quorum-Platform header with a report: the route is
	// exempt from the state-change rule, and this checks it still is.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// reportCounts is every sample of the reports' counter, by directive.
func reportCounts(t *testing.T, metrics *obs.Metrics) map[string]float64 {
	t.Helper()
	families, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]float64{}
	for _, family := range families {
		if family.GetName() != "quorum_platform_csp_reports_total" {
			continue
		}
		for _, sample := range family.GetMetric() {
			for _, label := range sample.GetLabel() {
				if label.GetName() == "directive" {
					counts[label.GetValue()] = sample.GetCounter().GetValue()
				}
			}
		}
	}
	return counts
}

// legacyReport is the body report-uri sends, as application/csp-report.
func legacyReport(directive, blocked string) string {
	return `{"csp-report":{"document-uri":"http://localhost:8080/","referrer":"","violated-directive":"` + directive +
		`","effective-directive":"` + directive + `","original-policy":"default-src 'none'","disposition":"enforce","blocked-uri":"` +
		blocked + `","status-code":200,"script-sample":""}}`
}

func TestAReportIsCountedByItsDirective(t *testing.T) {
	cases := []struct {
		name, contentType, body string
		want                    map[string]float64
	}{
		{
			"report-uri's format", "application/csp-report",
			legacyReport("script-src-elem", "https://evil.example/x.js"),
			map[string]float64{"script-src-elem": 1},
		},
		{
			"report-uri's format from a browser that names the directive only as violated", "application/csp-report",
			`{"csp-report":{"violated-directive":"style-src-elem 'self' 'nonce-abc'","blocked-uri":"inline"}}`,
			map[string]float64{"style-src-elem": 1},
		},
		{
			"the Reporting API's format, one report of several kinds", "application/reports+json",
			`[{"type":"csp-violation","age":10,"url":"http://localhost:8080/","body":{"effectiveDirective":"require-trusted-types-for","blockedURL":"trusted-types-sink","disposition":"enforce","sample":"Element innerHTML|<b>x</b>"}},` +
				`{"type":"csp-violation","age":11,"url":"http://localhost:8080/","body":{"effectiveDirective":"style-src-elem","blockedURL":"inline","disposition":"report"}},` +
				`{"type":"deprecation","age":12,"url":"http://localhost:8080/","body":{"id":"x"}}]`,
			map[string]float64{"require-trusted-types-for": 1, "style-src-elem": 1},
		},
		{
			"WebKit's, one report of the Reporting API's shape under report-uri's media type", "application/csp-report",
			`{"type":"csp-violation","url":"http://localhost:8080/","body":{"documentURL":"http://localhost:8080/","disposition":"enforce","effectiveDirective":"require-trusted-types-for","blockedURL":"trusted-types-sink","statusCode":200,"sample":"Element innerHTML|<b>x</b>"}}`,
			map[string]float64{"require-trusted-types-for": 1},
		},
		{
			"a directive the sender made up counts as other, whatever it says", "application/csp-report",
			legacyReport("made-up-by-a-stranger-7f3a", "https://evil.example/x.js"),
			map[string]float64{"other": 1},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			metrics := obs.NewMetrics()
			h := server.Handler(reportsConfig(), server.Deps{Metrics: metrics})

			rec := postReport(h, tc.contentType, tc.body)

			if rec.Code != http.StatusNoContent {
				t.Fatalf("answered %d %q, want 204", rec.Code, rec.Body)
			}
			got := reportCounts(t, metrics)
			if len(got) != len(tc.want) {
				t.Errorf("counted %v, want %v", got, tc.want)
			}
			for directive, n := range tc.want {
				if got[directive] != n {
					t.Errorf("counted %v under %s, want %v (all: %v)", got[directive], directive, n, got)
				}
			}
		})
	}

	for name, body := range map[string]string{
		"no JSON":                     `not json`,
		"a JSON string":               `"report"`,
		"an object that is no report": `{"hello":"world"}`,
		"an object of another type":   `{"type":"deprecation","body":{"effectiveDirective":"img-src"}}`,
		"an empty body":               ``,
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			metrics := obs.NewMetrics()
			h := server.Handler(reportsConfig(), server.Deps{Metrics: metrics})

			rec := postReport(h, "application/csp-report", body)

			var problem map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("body %q: %v", rec.Body, err)
			}
			if rec.Code != http.StatusBadRequest || problem["code"] != "request.invalid" {
				t.Errorf("answered %d %v, want 400 request.invalid", rec.Code, problem)
			}
			if len(reportCounts(t, metrics)) != 0 {
				t.Errorf("a body that is no report was counted: %v", reportCounts(t, metrics))
			}
		})
	}
}

func TestAReportOver64KiBIsRefused(t *testing.T) {
	// padded is a valid report of exactly size bytes.
	padded := func(size int) string {
		head := `{"csp-report":{"effective-directive":"script-src-elem","script-sample":"`
		const tail = `"}}`
		return head + strings.Repeat("x", size-len(head)-len(tail)) + tail
	}
	const limit = 64 << 10

	for _, tc := range []struct {
		name string
		size int
		want int
	}{
		{"exactly 64 KiB", limit, http.StatusNoContent},
		{"one byte over, which the handler counts", limit + 1, http.StatusRequestEntityTooLarge},
		{"far over, which Huma stops reading", 200 << 10, http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			metrics := obs.NewMetrics()
			h := server.Handler(reportsConfig(), server.Deps{Metrics: metrics})

			rec := postReport(h, "application/csp-report", padded(tc.size))

			if rec.Code != tc.want {
				t.Fatalf("answered %d, want %d (body %.120q)", rec.Code, tc.want, rec.Body)
			}
			if tc.want == http.StatusNoContent {
				return
			}
			var problem map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
				t.Fatalf("body %q: %v", rec.Body, err)
			}
			if problem["code"] != "request.too-large" || problem["title"] != "The request is over the platform's cap of 64.0 KiB." {
				t.Errorf("problem %v, want request.too-large with Decision 34's words and the cap of 64.0 KiB", problem)
			}
			if len(reportCounts(t, metrics)) != 0 {
				t.Errorf("a refused report was counted: %v", reportCounts(t, metrics))
			}
		})
	}
}

func TestReportsPastTenASecondAreThrottled(t *testing.T) {
	clk := newClock()
	metrics := obs.NewMetrics()
	h := server.Handler(reportsConfig(), server.Deps{Metrics: metrics, Clock: clk.Now})
	report := legacyReport("img-src", "https://evil.example/pixel.png")

	for i := 1; i <= 10; i++ {
		if rec := postReport(h, "application/csp-report", report); rec.Code != http.StatusNoContent {
			t.Fatalf("report %d answered %d, want 204", i, rec.Code)
		}
	}
	rec := postReport(h, "application/csp-report", report)

	var problem map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	if rec.Code != http.StatusTooManyRequests || problem["code"] != "request.throttled" {
		t.Fatalf("the eleventh answered %d %v, want 429 request.throttled", rec.Code, problem)
	}
	if got := rec.Header().Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After %q, want 1", got)
	}
	if got := reportCounts(t, metrics)["img-src"]; got != 10 {
		t.Errorf("counted %v, want 10: a throttled report is not counted", got)
	}

	clk.advance(time.Second)
	if rec := postReport(h, "application/csp-report", report); rec.Code != http.StatusNoContent {
		t.Errorf("a second later answered %d, want 204: the allowance is 10 a second", rec.Code)
	}
}

func TestAReportsLogLineHoldsTheDirectiveAndTheBlockedHostAlone(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := server.Handler(reportsConfig(), server.Deps{Logger: logger, Metrics: obs.NewMetrics()})

	postReport(h, "application/csp-report",
		`{"csp-report":{"document-uri":"http://localhost:8080/projects/secret-slug?token=document-secret","effective-directive":"script-src-elem",`+
			`"blocked-uri":"https://evil.example/path-secret/x.js?token=query-secret","script-sample":"sample-secret"}}`)
	postReport(h, "application/reports+json",
		`[{"type":"csp-violation","url":"http://localhost:8080/projects/secret-slug","body":{"effectiveDirective":"require-trusted-types-for",`+
			`"blockedURL":"trusted-types-sink","sample":"Element innerHTML|sample-secret"}}]`)
	postReport(h, "application/csp-report",
		`{"csp-report":{"effective-directive":"img-src","blocked-uri":"`+strings.Repeat("a", 500)+`://host"}}`)

	var lines []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(l), &entry); err == nil && entry["msg"] == "csp report" {
			lines = append(lines, entry)
		}
	}
	if len(lines) != 3 {
		t.Fatalf("%d report lines in the log, want 3:\n%s", len(lines), logs.String())
	}
	want := []struct{ directive, blocked string }{
		{"script-src-elem", "https://evil.example"},
		{"require-trusted-types-for", "trusted-types-sink"},
		{"img-src", "other"},
	}
	for i, w := range want {
		if lines[i]["directive"] != w.directive || lines[i]["blocked"] != w.blocked {
			t.Errorf("line %d holds directive %v, blocked %v, want %s and %s", i, lines[i]["directive"], lines[i]["blocked"], w.directive, w.blocked)
		}
		for key := range lines[i] {
			switch key {
			case "time", "level", "msg", "directive", "blocked", "id":
			default:
				t.Errorf("line %d holds the field %q: the directive and the blocked host are all a report line says", i, key)
			}
		}
	}
	for _, secret := range []string{"secret-slug", "document-secret", "path-secret", "query-secret", "sample-secret", "innerHTML"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log holds %q: never a page's address, a blocked path or query, or a sample", secret)
		}
	}
}
