package stats_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// agreeEnv is a world with every kind of finding the counts tell apart: open and resolved, undecided, judged
// each way, not exploitable and expired, suppressed, kept, unreviewed and discarded, of every age, new in each run, across
// four projects, one of which has no run.
func agreeEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t, "alpha", "beta", "gamma", "delta")
	e.upload("alpha", variant(t, "all-profiles.json", 1, func(doc map[string]any) {
		kept := doc["kept"].([]any)
		first := kept[0].(map[string]any)
		for i := 1; i <= 5; i++ {
			extra := map[string]any{}
			for k, v := range first {
				extra[k] = v
			}
			extra["id"] = fmt.Sprintf("a2000000000%d", i)
			extra["fingerprint"] = fmt.Sprintf("a2b3c4d5e6f7%04d:1", i)
			extra["file"] = fmt.Sprintf("src/extra/%d.ts", i)
			kept = append(kept, extra)
		}
		doc["kept"] = kept
	}), 201)
	// The second run finds two findings the first did not.
	e.upload("alpha", variant(t, "all-profiles.json", 2, func(doc map[string]any) {
		kept := doc["kept"].([]any)
		first := kept[0].(map[string]any)
		for i := 6; i <= 7; i++ {
			extra := map[string]any{}
			for k, v := range first {
				extra[k] = v
			}
			extra["id"] = fmt.Sprintf("a2000000000%d", i)
			extra["fingerprint"] = fmt.Sprintf("a2b3c4d5e6f7%04d:1", i)
			extra["file"] = fmt.Sprintf("src/extra/%d.ts", i)
			kept = append(kept, extra)
		}
		doc["kept"] = kept
	}), 201)
	n := e.numbers("alpha")
	n["extra"] = n["security|kept|src/extra/1.ts"]
	day := 24 * time.Hour
	for key, ago := range map[string]time.Duration{
		query: 100 * day, handler: 40 * day, save: 31 * day, build: 30 * day, names: 15 * day, token: 14 * day,
		fetch: 8 * day, "security|kept|src/extra/1.ts": 7 * day, "security|kept|src/extra/2.ts": 90 * day,
	} {
		e.firstSeen("alpha", n[key], ago)
	}
	e.decide("alpha", n[query], judge("true", 0))
	e.decide("alpha", n[handler], judge("false", 0))
	e.decide("alpha", n[save], judge("not-exploitable", 0))
	e.decide("alpha", n[build], map[string]any{"axis": "lifecycle", "value": "resolved"})
	e.decide("alpha", n[token], judge("true", 0))
	e.decide("alpha", n["security|kept|src/extra/1.ts"], judge("not-exploitable", 0))
	e.decide("alpha", n["security|kept|src/extra/3.ts"], judge("false", 0))
	e.decide("alpha", n[fetch], judge("true", 0))
	// One not exploitable judgement has run out, and reads as undecided.
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update decisions set expires_at = created_at + interval '1 second'
			where value = 'not-exploitable' and finding_id = (select id from findings where number = $1 and project_id = (select id from projects where slug = 'alpha'))`,
			n["security|kept|src/extra/1.ts"])
	})
	// Three findings are suppressed: one that no one judged, one judged true, and an old one that no one judged.
	for _, key := range []string{names, query, "security|kept|src/extra/2.ts"} {
		e.decide("alpha", n[key], map[string]any{"axis": "suppression", "value": "suppressed", "recheck": "file"})
	}
	e.read("beta", "minimal.json")
	e.decide("beta", e.numbers("beta")[handler], judge("true", 0))
	e.read("gamma", "minimal.json")
	return e
}

// counted is every count with the queue that lists it that an answer holds, found by its keys and not by its type,
// so that a count the web app is given and this test does not know of is still read.
type counted struct {
	path  string
	count int
	where struct{ project, line string }
}

func collect(e *env, path string, into *[]counted) {
	e.T.Helper()
	rec := e.Do(http.MethodGet, path, e.viewer, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("GET %s answered %d %q", path, rec.Code, rec.Body)
	}
	var body any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		e.T.Fatal(err)
	}
	var walk func(v any, where string)
	walk = func(v any, where string) {
		switch v := v.(type) {
		case map[string]any:
			matched := map[string]bool{}
			for _, pair := range [][2]string{{"count", "filter"}, {"of", "ofFilter"}, {"total", "filter"}} {
				number, isNumber := v[pair[0]].(float64)
				filter, isObject := v[pair[1]].(map[string]any)
				if !isNumber || !isObject {
					continue
				}
				matched[pair[1]] = true
				item := counted{path: path + " " + where + pair[0], count: int(number)}
				item.where.project, _ = filter["project"].(string)
				item.where.line, _ = filter["q"].(string)
				*into = append(*into, item)
			}
			for _, key := range []string{"filter", "ofFilter"} {
				// The oldest undecided finding's filter lists the findings it is the oldest of, and counts none.
				if strings.HasSuffix(where, "oldestUndecided.") && key == "filter" {
					if f, _ := v[key].(map[string]any); f["q"] != "status:open judgement:undecided" || f["sort"] != "first-seen" {
						e.T.Errorf("%s holds the oldest undecided finding's filter %v, want the undecided queue by first seen", path, f)
					}
					continue
				}
				if _, holds := v[key]; holds && !matched[key] {
					e.T.Errorf("%s %s holds %q beside no count this test knows to compare: teach it the shape", path, where, key)
				}
			}
			for k, child := range v {
				walk(child, where+k+".")
			}
		case []any:
			for i, child := range v {
				walk(child, fmt.Sprintf("%s%d.", where, i))
			}
		}
	}
	walk(body, "")
}

// shown is what the queue lists at a filter: a project's own, or, with no project, the queue across projects.
func (e *env) shown(project, line string) int {
	e.T.Helper()
	target := "/v1/projects/" + project + "/findings"
	if project == "" {
		target = "/v1/findings"
	}
	return get[findings.Queue](e, target+"?limit=1&q="+url.QueryEscape(line)).Shown
}

// requireAgreement reads the counts of the paths, compares each with the queue at its filter, both as the person reads them,
// and wants the world to prove enough: so many counts, and so many that are not zero.
func (e *env) requireAgreement(t *testing.T, paths []string, compared, notZero int) {
	t.Helper()
	var all []counted
	for _, path := range paths {
		collect(e, path, &all)
	}
	nonzero := 0
	for _, c := range all {
		want := e.shown(c.where.project, c.where.line)
		if c.count != want {
			t.Errorf("%s counts %d, and the queue of %q in %q lists %d", c.path, c.count, c.where.line, c.where.project, want)
		}
		if want > 0 {
			nonzero++
		}
	}
	if len(all) < compared || nonzero < notZero {
		t.Errorf("%d counts were compared, %d of them not zero: the world proves too little", len(all), nonzero)
	}
	t.Logf("%d counts compared with their queues, %d of them not zero", len(all), nonzero)
}

func TestEveryCountEqualsTheQueueAtItsFilter(t *testing.T) {
	e := agreeEnv(t)
	across := []string{"/v1/stats/summary", "/v1/stats/open?by=project", "/v1/stats/age", "/v1/attention", "/v1/projects"}
	ofAlpha := []string{
		"/v1/stats/open?by=profile&project=alpha", "/v1/stats/open?by=folder&project=alpha", "/v1/stats/age?project=alpha", "/v1/attention?project=alpha",
		"/v1/stats/held?by=agreement&project=alpha", "/v1/stats/held?by=level&project=alpha", "/v1/stats/held?by=profile&project=alpha", "/v1/projects/alpha",
	}
	e.requireAgreement(t, slices.Concat(across, ofAlpha, []string{
		"/v1/stats/open?by=profile&project=beta", "/v1/stats/age?project=beta", "/v1/projects/beta", "/v1/projects/gamma", "/v1/projects/delta",
		"/v1/stats/open?by=profile&project=gamma",
	}), 60, 25)

	t.Run("a person of one project", func(t *testing.T) {
		one := *e
		one.viewer, _ = e.SignInOn("one", authz.Viewer, "alpha")
		one.requireAgreement(t, slices.Concat(across, ofAlpha), 40, 20)
		if whole, theirs := e.shown("", "status:all judgement:all"), one.shown("", "status:all judgement:all"); theirs == 0 || theirs >= whole {
			t.Errorf("they are shown %d findings across projects and the organization's viewer %d, want some and fewer", theirs, whole)
		}
	})

	t.Run("the suppressed findings are those the queue lists as suppressed", func(t *testing.T) {
		const suppressed = "status:open judgement:all suppression:suppressed"
		var project struct {
			Summary struct{ Suppressed int }
		}
		if rec := e.Do(http.MethodGet, "/v1/projects/alpha", e.viewer, ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &project) != nil {
			t.Fatalf("the project answered %d %q", rec.Code, rec.Body)
		}
		if want := e.shown("alpha", suppressed); want != 3 || project.Summary.Suppressed != want {
			t.Errorf("the project's summary counts %d suppressed findings, and its queue lists %d, want the 3 that were suppressed", project.Summary.Suppressed, want)
		}
		var overview struct{ Suppressed int }
		if rec := e.Do(http.MethodGet, "/v1/stats/summary", e.viewer, ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &overview) != nil {
			t.Fatalf("the overview answered %d %q", rec.Code, rec.Body)
		}
		if want := e.shown("", suppressed); overview.Suppressed != want {
			t.Errorf("the overview counts %d suppressed findings, and the queue across projects lists %d", overview.Suppressed, want)
		}
	})
}
