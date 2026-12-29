package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

// everyFinding is the filter that keeps every finding, whatever its list, decision or lifecycle.
var everyFinding = url.QueryEscape("status:all judgement:all list:all")

// reads are the addresses the test asks of each route that is read with a role on any project. spans is those whose answer,
// for a person who holds every project, is another once a project more has findings: a test whose second project changed
// nothing for anyone would prove nothing of who does not hold it.
type reads struct{ spans, others []string }

var heldReads = map[string]reads{
	"/v1/projects": {spans: []string{"", "?archived=include", "?archived=only"}},
	"/v1/findings": {
		spans:  []string{"", "?q=" + everyFinding, "?q=" + everyFinding + "&sort=file&limit=200", "?q=project:beta", "?q=project:gamma", "?q=project:beta+" + everyFinding, "?q=identity:proposed"},
		others: []string{"?q=project:alpha", "?q=project:no-such"},
	},
	"/v1/settings/triage":      {others: []string{""}},
	"/v1/attention":            {spans: []string{"", "?project=beta"}, others: []string{"?project=alpha"}},
	"/v1/stats/summary":        {spans: []string{""}},
	"/v1/stats/open":           {spans: []string{"?by=project", "?by=profile&project=beta", "?by=folder&project=beta"}, others: []string{"?by=profile&project=alpha", "?by=folder&project=alpha"}},
	"/v1/stats/runs":           {spans: []string{"?project=beta"}, others: []string{"?project=alpha"}},
	"/v1/stats/age":            {spans: []string{"", "?project=beta"}, others: []string{"?project=alpha"}},
	"/v1/stats/judgement-time": {spans: []string{"", "?project=beta"}, others: []string{"?project=alpha"}},
	"/v1/stats/held": {
		spans:  []string{"?by=agreement&project=beta", "?by=level&project=beta", "?by=profile&project=beta"},
		others: []string{"?by=agreement&project=alpha", "?by=level&project=alpha", "?by=profile&project=alpha"},
	},
	"/v1/stats/proposals": {spans: []string{"", "?project=beta"}, others: []string{"?project=alpha"}},
}

// projectReads are the addresses of a project's own routes, of alpha.
var projectReads = []string{
	"/v1/projects/alpha", "/v1/projects/alpha/rules", "/v1/projects/alpha/runs", "/v1/projects/alpha/runs/1", "/v1/projects/alpha/runs/1/result",
	"/v1/projects/alpha/findings?q=" + everyFinding, "/v1/projects/alpha/findings/1", "/v1/projects/alpha/findings/2", "/v1/projects/alpha/findings/1/proposals",
}

// resultOf is minimal.json as the run n, its kept finding in the function and with the fingerprint given: two such results of
// one function with another fingerprint each make a proposal that the findings may be one.
func resultOf(t *testing.T, n int, function, fingerprint string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", "minimal.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	doc["meta"].(map[string]any)["durationMs"] = float64(n)
	kept := doc["kept"].([]any)[0].(map[string]any)
	kept["fingerprint"], kept["function"] = fingerprint, function
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// A person who reads one project is told nothing of another by any route: every answer they get is the same, to the byte,
// before the other project exists and once it holds runs, findings, proposals and decisions made in one batch with theirs.
func TestAPersonOfOneProjectLearnsNothingOfAnother(t *testing.T) {
	clock := platformtest.NewClock(time.Now())
	p := platformtest.New(t, platformtest.Options{Clock: clock.Now})
	p.AddProject("alpha")
	admin, _ := p.SignIn("amy", authz.Admin)
	triager, _ := p.SignIn("tia", authz.Triager)
	everywhere, _ := p.SignIn("vic", authz.Viewer)
	theirOwn, _ := p.SignInOn("ada", authz.Admin, "alpha")
	theirTeams, _ := p.SignInThroughTeam("bob", "first", authz.Viewer, "alpha")

	send := func(target, body string, want int) string {
		t.Helper()
		rec := p.Do(http.MethodPost, target, triager, body)
		if rec.Code != want {
			t.Fatalf("POST %s answered %d %q, want %d", target, rec.Code, rec.Body, want)
		}
		return rec.Body.String()
	}
	fill := func(project string) {
		t.Helper()
		// The second result has the finding of the first under another fingerprint, which is a proposal, and the third a finding of
		// its own, which nobody judges.
		for i, found := range [][2]string{{"handleUpload", "1111111111111111:1"}, {"handleUpload", "2222222222222222:1"}, {"readToken", "3333333333333333:1"}} {
			send("/v1/projects/"+project+"/runs", resultOf(t, 1000+i, found[0], found[1]), http.StatusCreated)
		}
	}
	batch := func(project string) string {
		t.Helper()
		var made struct {
			Batch    string `json:"batch"`
			Recorded int    `json:"recorded"`
		}
		answer := send("/v1/decisions", fmt.Sprintf(`{"axis":"judgement","value":"true","items":[{"project":%q,"finding":1},{"project":%q,"finding":2}]}`, project, project), http.StatusOK)
		if err := json.Unmarshal([]byte(answer), &made); err != nil || made.Recorded != 2 {
			t.Fatalf("the batch answered %q (%v), want two findings recorded", answer, err)
		}
		return made.Batch
	}

	// What is read: every route the registry says is held on any project, and the project's own.
	var spans, others []string
	others = append(others, projectReads...)
	others = append(others, "/v1/projects/beta", "/v1/projects/beta/findings", "/v1/projects/beta/findings/1", "/v1/projects/gamma/runs/1", "/v1/me")
	for _, route := range p.Registry.Routes() {
		if route.Of() != routes.Held || !strings.HasPrefix(route.Pattern, "/") || route.Method != http.MethodGet {
			continue
		}
		read, known := heldReads[route.Pattern]
		if !known {
			t.Errorf("GET %s is held on any project and this test does not read it: add what it is asked to heldReads", route.Pattern)
		}
		for _, query := range read.spans {
			spans = append(spans, route.Pattern+query)
		}
		for _, query := range read.others {
			others = append(others, route.Pattern+query)
		}
	}
	answers := func(cookie *http.Cookie) map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, target := range slices.Concat(spans, others) {
			rec := p.Do(http.MethodGet, target, cookie, "")
			out[target] = fmt.Sprint(rec.Code, " ", rec.Body)
		}
		return out
	}

	fill("alpha")
	shared := batch("alpha")
	owners, teams, all := answers(theirOwn), answers(theirTeams), answers(everywhere)

	for _, project := range []string{"beta", "gamma"} {
		p.AddProject(project)
		fill(project)
		theirs := batch(project)
		// One batch over the three projects, as an admin of the organization can decide.
		p.AsOwner(func(o platformtest.Owner) { o.Exec("update decisions set batch = $1 where batch = $2", shared, theirs) })
	}
	if rec := p.Do(http.MethodPost, "/v1/projects/gamma/archive", admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving gamma answered %d %q", rec.Code, rec.Body)
	}
	// Someone else holds a role there, through a team these people are not in.
	p.SignInThroughTeam("eve", "second", authz.Admin, "beta")
	p.SetTeamRoleOn("second", authz.Admin, "gamma")

	for who, read := range map[string]struct {
		before map[string]string
		cookie *http.Cookie
	}{"a role of their own": {owners, theirOwn}, "a role of their team's": {teams, theirTeams}} {
		after := answers(read.cookie)
		for _, target := range slices.Concat(spans, others) {
			if after[target] != read.before[target] {
				t.Errorf("with %s on alpha, GET %s answers otherwise once beta and gamma exist:\nbefore %s\nafter  %s", who, target, read.before[target], after[target])
			}
		}
		for _, target := range projectReads {
			if !strings.HasPrefix(after[target], "200 ") {
				t.Errorf("with %s on alpha, GET %s answers %s, want it read", who, target, after[target])
			}
		}
	}
	after := answers(everywhere)
	for _, target := range spans {
		if after[target] == all[target] {
			t.Errorf("GET %s answers the organization's viewer the same with beta and gamma as without: this test proves nothing of it: %s", target, after[target])
		}
	}
}
