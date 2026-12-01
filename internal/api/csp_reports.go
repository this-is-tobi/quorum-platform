package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

const (
	// maxReportBytes is the most a report's body may hold.
	maxReportBytes = 64 << 10
	// reportsPerSecond is how many requests the whole server takes in a second.
	reportsPerSecond = 10
	// maxReportsPerRequest bounds what one request counts and logs: a browser sends
	// a few reports at once, and a body of 64 KiB can hold thousands of empty ones.
	maxReportsPerRequest = 20
)

// cspDirectives are the directives a report may name, the closed set a metric
// label and a log field are drawn from: the sender chooses the text of a report,
// and a label must not be its.
var cspDirectives = map[string]bool{
	"default-src": true, "script-src": true, "script-src-elem": true, "script-src-attr": true,
	"style-src": true, "style-src-elem": true, "style-src-attr": true, "img-src": true,
	"connect-src": true, "font-src": true, "object-src": true, "media-src": true,
	"frame-src": true, "child-src": true, "worker-src": true, "manifest-src": true,
	"prefetch-src": true, "base-uri": true, "form-action": true, "frame-ancestors": true,
	"navigate-to": true, "sandbox": true, "require-trusted-types-for": true, "trusted-types": true,
	"upgrade-insecure-requests": true, "block-all-mixed-content": true,
}

// blockedKeywords are what a browser writes in place of an address when what was
// blocked has none, or none worth giving.
var blockedKeywords = map[string]bool{
	"inline": true, "eval": true, "wasm-eval": true, "data": true, "blob": true,
	"filesystem": true, "about": true, "trusted-types-sink": true, "trusted-types-policy": true,
}

var (
	schemeShape = regexp.MustCompile(`^[a-z][a-z0-9+.-]{0,15}$`)
	hostShape   = regexp.MustCompile(`^[A-Za-z0-9.:\[\]-]{1,255}$`)
)

// The tag names the first of the two media types, so that Huma documents the
// operation's own and no application/octet-stream beside them.
type cspReportsInput struct {
	RawBody []byte `contentType:"application/csp-report"`
}

// RegisterCSPReports adds POST /v1/csp-reports, public: the browser sends the
// policy's reports itself, in either of its two formats, from whichever page broke
// the policy. Each report is counted by its directive and logged with the blocked
// address's scheme and host, never a sample of the page; the whole server takes
// ten requests a second, and a body over 64 KiB is refused.
func RegisterCSPReports(a huma.API, reg *routes.Registry, metrics *obs.Metrics, now func() time.Time) {
	limiter := newBucket(reportsPerSecond, now)
	op := huma.Operation{
		OperationID: "post-csp-reports",
		Method:      http.MethodPost,
		Path:        "/v1/csp-reports",
		Summary:     "Receive a browser's content security policy reports",
		Description: "Takes report-uri's format (application/csp-report) and the Reporting API's (application/reports+json). " +
			"The platform counts each report by the directive it names and keeps nothing else.",
		Tags:          []string{"app"},
		DefaultStatus: http.StatusNoContent,
		// One byte more than the cap, so that the handler, which counts the body, is
		// the one that refuses a body of exactly one byte over, as it refuses the rest.
		MaxBodyBytes:    maxReportBytes + 1,
		BodyReadTimeout: 5 * time.Second,
		RequestBody: &huma.RequestBody{
			Required: true,
			Content: map[string]*huma.MediaType{
				"application/csp-report":   {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				"application/reports+json": {Schema: &huma.Schema{Type: "string", Format: "binary"}},
			},
		},
	}
	Register(a, reg, op, routes.Public, func(ctx context.Context, in *cspReportsInput) (*struct{}, error) {
		if !limiter.allow() {
			return nil, huma.ErrorWithHeaders(
				problem.New(http.StatusTooManyRequests, "request.throttled", "Too many reports: try again in a second."),
				http.Header{"Retry-After": {"1"}})
		}
		if len(in.RawBody) > maxReportBytes {
			return nil, tooLarge(&op)
		}
		reports, err := parseReports(in.RawBody)
		if err != nil {
			return nil, problem.New(http.StatusBadRequest, "request.invalid", "The request is not valid: the body is not a content security policy report.")
		}
		for _, report := range reports {
			metrics.CSPReports.WithLabelValues(report.directive).Inc()
			obs.Log(ctx).Info("csp report", "directive", report.directive, "blocked", report.blocked, "id", obs.RequestID(ctx))
		}
		return &struct{}{}, nil
	})
}

// report is what a report says that the platform keeps: the directive, from the
// closed set, and the blocked address as scheme and host.
type report struct{ directive, blocked string }

// entry is one report of the Reporting API's format.
type entry struct {
	Type string `json:"type"`
	Body struct {
		Effective string `json:"effectiveDirective"`
		Blocked   string `json:"blockedURL"`
	} `json:"body"`
}

func (e entry) report() report {
	return report{directiveOf(e.Body.Effective, ""), blockedOf(e.Body.Blocked)}
}

// parseReports reads the three shapes a browser sends: report-uri's object, whose
// csp-report member holds the violation; the Reporting API's array of reports, of
// which the csp-violation ones count; and WebKit's, which sends one report of the
// Reporting API's shape, not in an array, under report-uri's media type.
func parseReports(body []byte) ([]report, error) {
	body = bytes.TrimSpace(body)
	switch {
	case bytes.HasPrefix(body, []byte("{")):
		var object struct {
			Legacy *struct {
				Effective string `json:"effective-directive"`
				Violated  string `json:"violated-directive"`
				Blocked   string `json:"blocked-uri"`
			} `json:"csp-report"`
			entry
		}
		if err := json.Unmarshal(body, &object); err != nil {
			return nil, err
		}
		switch {
		case object.Legacy != nil:
			return []report{{directiveOf(object.Legacy.Effective, object.Legacy.Violated), blockedOf(object.Legacy.Blocked)}}, nil
		case object.Type == "csp-violation":
			return []report{object.report()}, nil
		}
		return nil, errors.New("no csp-report")
	case bytes.HasPrefix(body, []byte("[")):
		var entries []entry
		if err := json.Unmarshal(body, &entries); err != nil {
			return nil, err
		}
		var reports []report
		for _, e := range entries {
			if e.Type == "csp-violation" && len(reports) < maxReportsPerRequest {
				reports = append(reports, e.report())
			}
		}
		return reports, nil
	}
	return nil, errors.New("neither an object nor an array")
}

// directiveOf is the directive a report names, as one of the closed set, else
// "other". The effective directive is the one to read; an older browser gives the
// violated one alone, with the policy's text after the name.
func directiveOf(effective, violated string) string {
	name := effective
	if name == "" {
		name = violated
	}
	name, _, _ = strings.Cut(strings.TrimSpace(name), " ")
	if name = strings.ToLower(name); cspDirectives[name] {
		return name
	}
	return "other"
}

// blockedOf reduces what a report says was blocked to what a log may keep: one of
// the keywords a browser writes for what has no address, or the address's scheme
// and host, with neither path, query nor fragment, which can hold a person's data.
// Anything else is "other".
func blockedOf(raw string) string {
	if blockedKeywords[raw] {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || !schemeShape.MatchString(u.Scheme) || !hostShape.MatchString(u.Host) {
		return "other"
	}
	return u.Scheme + "://" + u.Host
}

// bucket allows a number of requests a second, with the same number as the most
// it allows at once, refilled by the clock it is given.
type bucket struct {
	mu     sync.Mutex
	now    func() time.Time
	rate   float64
	tokens float64
	last   time.Time
}

func newBucket(perSecond int, now func() time.Time) *bucket {
	return &bucket{now: now, rate: float64(perSecond), tokens: float64(perSecond), last: now()}
}

func (b *bucket) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if t := b.now(); t.After(b.last) {
		b.tokens = math.Min(b.rate, b.tokens+t.Sub(b.last).Seconds()*b.rate)
		b.last = t
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
