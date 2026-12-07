package stats_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

// keysOf are the groups' keys in the order the answer gives them.
func keysOf(groups []stats.OpenGroup) []string {
	keys := make([]string, len(groups))
	for i, g := range groups {
		keys[i] = g.Key
	}
	return keys
}

func TestOpenStatsGroupsByProjectAndByProfile(t *testing.T) {
	e := newEnv(t, "alpha", "beta", "delta", "gamma", "theta", "nothing")
	e.read("alpha", "all-profiles.json")
	e.read("theta", "all-profiles.json")
	for _, project := range []string{"beta", "delta", "gamma"} {
		e.read(project, "minimal.json")
	}
	alpha, theta := e.numbers("alpha"), e.numbers("theta")
	// Alpha: one true, one false, one not exploitable of its 7 open findings; the unreviewed one is open and undecided.
	e.decide("alpha", alpha[query], judge("true", 0))
	e.decide("alpha", alpha[handler], judge("false", 0))
	e.decide("alpha", alpha[save], judge("not-exploitable", 0))
	// Theta: 6 of its 7 judged, so that it ties beta and delta on undecided and wins on open.
	for _, key := range []string{query, handler, save, build, names, token} {
		e.decide("theta", theta[key], judge("true", 0))
	}
	// Gamma's one finding is judged: nothing undecided there.
	e.decide("gamma", e.numbers("gamma")["code-review|kept|src/handler.ts"], judge("true", 0))

	got := get[stats.OpenStats](e, "/v1/stats/open?by=project")

	if got.By != "project" || got.AsOf.IsZero() {
		t.Errorf("the answer is by %q as of %v, want by project", got.By, got.AsOf)
	}
	if want := []string{"alpha", "theta", "beta", "delta", "gamma"}; !slices.Equal(keysOf(got.Groups), want) {
		t.Fatalf("the groups are %v, want %v: by undecided, then open, then key, and the project with nothing open left out", keysOf(got.Groups), want)
	}
	first := got.Groups[0]
	if first.Label != "alpha" || first.Open.Count != 7 || first.Undecided.Count != 4 || first.True.Count != 1 || first.NotExploitable.Count != 1 ||
		first.False.Count != 1 || first.Unreviewed.Count != 1 {
		t.Errorf("alpha is %+v, want 7 open of which 4 undecided, 1 true, 1 not exploitable, 1 false and 1 unreviewed", first)
	}
	for _, g := range got.Groups {
		if sum := g.Undecided.Count + g.True.Count + g.NotExploitable.Count + g.False.Count; sum != g.Open.Count {
			t.Errorf("%s: the four judgements add up to %d of %d open", g.Key, sum, g.Open.Count)
		}
	}
	if want := (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:not-exploitable"}); *first.NotExploitable.Filter != want {
		t.Errorf("alpha's not exploitable carries %+v, want %+v", *first.NotExploitable.Filter, want)
	}
	if want := (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:all list:unreviewed"}); *first.Unreviewed.Filter != want {
		t.Errorf("alpha's unreviewed carries %+v, want %+v", *first.Unreviewed.Filter, want)
	}

	t.Run("by profile, in the project asked for", func(t *testing.T) {
		byProfile := get[stats.OpenStats](e, "/v1/stats/open?by=profile&project=alpha")
		if want := []string{"security", "performance", "security-strict", "team-style", "best-practices", "code-review"}; !slices.Equal(keysOf(byProfile.Groups), want) {
			t.Fatalf("the profiles are %v, want %v", keysOf(byProfile.Groups), want)
		}
		security := byProfile.Groups[0]
		if security.Label != "security" || security.Open.Count != 2 || security.Undecided.Count != 1 || security.True.Count != 1 || security.Unreviewed.Count != 1 {
			t.Errorf("security is %+v, want 2 open: the kept one judged true and the unreviewed one undecided", security)
		}
		if want := (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:undecided profile:security"}); *security.Undecided.Filter != want {
			t.Errorf("security's undecided carries %+v, want %+v", *security.Undecided.Filter, want)
		}
	})

	t.Run("an expired not exploitable judgement is undecided", func(t *testing.T) {
		e.clock.Advance(181 * 24 * time.Hour)
		after := get[stats.OpenStats](e, "/v1/stats/open?by=project").Groups[0]
		if after.Key != "alpha" || after.NotExploitable.Count != 0 || after.Undecided.Count != 5 {
			t.Errorf("alpha 181 days on is %+v, want the not exploitable one read as undecided: 5 undecided and none not exploitable", after)
		}
	})

	t.Run("a request that does not go together is refused in the words of a rule", func(t *testing.T) {
		for path, want := range map[string]struct {
			status int
			code   string
			title  string
		}{
			"/v1/stats/open?by=profile":                 {http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: project: by=profile needs a project."},
			"/v1/stats/open?by=project&project=alpha":   {http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: project: by=project reads every project."},
			"/v1/stats/open?by=profile&project=nowhere": {http.StatusNotFound, "project.not-found", "No such project."},
		} {
			status, problem := e.problemOf(path)
			if status != want.status || problem["code"] != want.code || problem["title"] != want.title {
				t.Errorf("GET %s answered %d %v, want %d %s %q", path, status, problem, want.status, want.code, want.title)
			}
		}
		for _, path := range []string{"/v1/stats/open", "/v1/stats/open?by=owner"} {
			if status, problem := e.problemOf(path); status != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" {
				t.Errorf("GET %s answered %d %v, want 422 request.invalid", path, status, problem)
			}
		}
	})
}

func TestAnOrganizationWithNoOpenFindingHasNoGroups(t *testing.T) {
	e := newEnv(t, "alpha")
	got := get[stats.OpenStats](e, "/v1/stats/open?by=project")
	if got.Groups == nil || len(got.Groups) != 0 {
		t.Errorf("the groups are %#v, want an empty list and not none", got.Groups)
	}
}
