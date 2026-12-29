package stats_test

import (
	"net/http"
	"testing"
	"time"
)

func TestTheOrganizationsAggregatesLeaveArchivedProjectsOut(t *testing.T) {
	e := newEnv(t, "alpha")
	e.read("alpha", "all-profiles.json")
	now := e.clock.Now()
	e.at(now.Add(-time.Hour), func() { e.decide("alpha", e.numbers("alpha")[query], judge("true", 4000)) })

	organization := []string{
		"/v1/stats/summary", "/v1/stats/open?by=project", "/v1/stats/age", "/v1/stats/judgement-time", "/v1/attention",
	}
	beta := []string{
		"/v1/stats/open?by=profile&project=beta", "/v1/stats/open?by=folder&project=beta", "/v1/stats/age?project=beta", "/v1/stats/judgement-time?project=beta",
		"/v1/attention?project=beta", "/v1/stats/runs?project=beta", "/v1/stats/held?by=level&project=beta",
	}
	bodies := func(paths []string) map[string]string {
		out := map[string]string{}
		for _, path := range paths {
			rec := e.Do(http.MethodGet, path, e.viewer, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s answered %d %q", path, rec.Code, rec.Body)
			}
			out[path] = rec.Body.String()
		}
		return out
	}
	alone := bodies(organization)

	// Beta holds open findings, one a person judged, and a run stored unread, which an aggregate counts or lists
	// while beta is active.
	e.AddProject("beta")
	e.read("beta", "all-profiles.json")
	e.upload("beta", fixtureBytes(t, "newer.json"), http.StatusAccepted)
	e.at(now.Add(-time.Hour), func() { e.decide("beta", e.numbers("beta")[handler], judge("false", 6000)) })
	active, own := bodies(organization), bodies(beta)
	for path, body := range active {
		if body == alone[path] {
			t.Errorf("GET %s answers %q with beta active and without it: the project adds nothing to it, which the test needs", path, body)
		}
	}

	if rec := e.Do(http.MethodPost, "/v1/projects/beta/archive", e.admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving answered %d %q", rec.Code, rec.Body)
	}

	for path, body := range bodies(organization) {
		if body != alone[path] {
			t.Errorf("GET %s answers %q with beta archived, want what it answered before beta was added: %q", path, body, alone[path])
		}
	}
	for path, body := range bodies(beta) {
		if body != own[path] {
			t.Errorf("GET %s answers %q with beta archived, want what it answered before: %q", path, body, own[path])
		}
	}

	if rec := e.Do(http.MethodPost, "/v1/projects/beta/restore", e.admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("restoring answered %d %q", rec.Code, rec.Body)
	}
	for path, body := range bodies(organization) {
		if body != active[path] {
			t.Errorf("GET %s answers %q with beta restored, want what it answered while beta was active: %q", path, body, active[path])
		}
	}
}
