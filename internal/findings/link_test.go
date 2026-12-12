package findings_test

import (
	"encoding/json"
	"maps"
	"reflect"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

const (
	headCommit   = "3333333333333333333333333333333333333333"
	pathsCommit  = "4444444444444444444444444444444444444444"
	sha256Commit = "5555555555555555555555555555555555555555555555555555555555555555"
)

// githubClaims are the claims of a CI job of GitHub, as the exchange keeps them with a run; a case edits a copy.
func githubClaims() map[string]any {
	return map[string]any{
		"forge": "github", "host": "github.com", "repository": "example/project", "repositoryId": 74,
		"workflow": ".github/workflows/quorum.yml", "ref": "refs/heads/main", "event": "push",
		"commit": pathsCommit, "runId": 1234, "runAttempt": 1,
	}
}

func claimsWith(edit func(claims map[string]any)) map[string]any {
	claims := maps.Clone(githubClaims())
	edit(claims)
	return claims
}

func rangeSource(head string) map[string]any {
	return map[string]any{"kind": "range", "base": headCommit, "mergeBase": headCommit, "head": head, "objectFormat": "sha1"}
}

// markAsCI makes a run a CI job's as a submission would: its provenance, no uploader, and the claims as they are kept,
// or none. A source is written as it is whatever the contracts allow, since the page reads what is stored.
func (e *env) markAsCI(run int, claims, source map[string]any) {
	e.T.Helper()
	var kept any
	if claims != nil {
		kept = string(encode(e.T, claims))
	}
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update runs set provenance = 'ci', uploaded_by = null, claims = $1::jsonb, source = $2::jsonb where number = $3",
			kept, string(encode(e.T, source)), run)
	})
}

// A finding's page names where its file is on the forge of the run that found it last, so that the app can link the
// line: the host and the repository of the CI job's claims, and the commit the review's diff ended at, the head of a
// range or the commit of a list of paths. It names nothing for a run no CI submitted, and nothing a link could not be
// built from: a host that is neither a host name nor an address, a repository that is no owner and name, a commit that is
// no full hash, a source of changes no commit holds, a forge whose addresses are not known. The same rules are the app's
// own (forge.ts).
func TestAFindingPageLinksItsFileOnTheForgeOfACIRun(t *testing.T) {
	e := newEnv(t)
	good := &findings.SourceLink{Host: "github.com", Repository: "example/project", Commit: headCommit}
	paths := map[string]any{"kind": "paths", "commit": pathsCommit, "paths": []any{"src/handler.ts"}, "skips": false, "objectFormat": "sha1"}
	local := map[string]any{"kind": "local", "head": headCommit, "objectFormat": "sha1"}
	staged := map[string]any{"kind": "staged", "head": nil, "objectFormat": "sha1"}
	diff := map[string]any{"kind": "diff"}
	with := func(key string, value any) map[string]any {
		return claimsWith(func(claims map[string]any) { claims[key] = value })
	}

	run := 0
	for _, tc := range []struct {
		name   string
		claims map[string]any
		source map[string]any
		want   *findings.SourceLink
	}{
		{"a CI run of a range", githubClaims(), rangeSource(headCommit), good},
		{"a CI run of paths, at the commit they were reviewed at", githubClaims(), paths, &findings.SourceLink{Host: "github.com", Repository: "example/project", Commit: pathsCommit}},
		{"a CI run of a sha256 repository", githubClaims(), rangeSource(sha256Commit), &findings.SourceLink{Host: "github.com", Repository: "example/project", Commit: sha256Commit}},
		{"a repository of dots, hyphens and underscores", with("repository", "a.b-c/d_e.f"), rangeSource(headCommit), &findings.SourceLink{Host: "github.com", Repository: "a.b-c/d_e.f", Commit: headCommit}},
		{"a host of one label", with("host", "forge"), rangeSource(headCommit), &findings.SourceLink{Host: "forge", Repository: "example/project", Commit: headCommit}},
		{"an upload has no claims", nil, rangeSource(headCommit), nil},
		{"local changes are no commit", githubClaims(), local, nil},
		{"staged changes are no commit", githubClaims(), staged, nil},
		{"a diff names no commit", githubClaims(), diff, nil},
		{"a forge that is not GitHub", with("forge", "gitlab"), rangeSource(headCommit), nil},
		{"a host with a port", with("host", "localhost:8443"), rangeSource(headCommit), nil},
		{"a host with a slash", with("host", "github.com/example"), rangeSource(headCommit), nil},
		{"a host that is a scheme", with("host", "javascript:alert(1)"), rangeSource(headCommit), nil},
		{"a host with a credential", with("host", "user@github.com"), rangeSource(headCommit), nil},
		{"a host that begins with a hyphen", with("host", "-github.com"), rangeSource(headCommit), nil},
		{"a host with an empty label", with("host", "github..com"), rangeSource(headCommit), nil},
		{"no host", with("host", ""), rangeSource(headCommit), nil},
		{"a repository of three segments", with("repository", "a/b/c"), rangeSource(headCommit), nil},
		{"a repository of one segment", with("repository", "project"), rangeSource(headCommit), nil},
		{"a repository of two dot segments", with("repository", "../.."), rangeSource(headCommit), nil},
		{"a repository with a dot segment between", with("repository", "a/./b"), rangeSource(headCommit), nil},
		{"a repository whose name is two dots", with("repository", "example/.."), rangeSource(headCommit), nil},
		{"a repository with a query", with("repository", "example/project?x=1"), rangeSource(headCommit), nil},
		{"a repository with a space", with("repository", "example/pro ject"), rangeSource(headCommit), nil},
		{"a head that is a name", githubClaims(), rangeSource("HEAD"), nil},
		{"a head in capitals", githubClaims(), rangeSource("ABCDEF0123456789ABCDEF0123456789ABCDEF01"), nil},
		{"a head of 39 characters", githubClaims(), rangeSource(headCommit[:39]), nil},
		{"a head of 41 characters", githubClaims(), rangeSource(headCommit + "3"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Every case is a run of its own, which finds the one finding again, so that the page reads the occurrence of the last.
			run++
			result := fixture(t, "minimal.json")
			meta, _ := result["meta"].(map[string]any)
			meta["durationMs"] = 1000 + run
			e.upload("alpha", encode(t, result))
			if tc.claims != nil {
				e.markAsCI(run, tc.claims, tc.source)
			}

			got := e.pageOf(1).Occurrence.Link

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("the page's link is %+v, want %+v", got, tc.want)
			}
		})
	}
}

// A run whose provenance is CI's and whose claims were never kept is no CI run the app can name a forge of.
func TestAFindingPageOfACIRunWithNoClaimsHasNoLink(t *testing.T) {
	e := newEnv(t)
	e.upload("alpha", fixtureBytes(t, "minimal.json"))
	e.markAsCI(1, nil, rangeSource(headCommit))

	if got := e.pageOf(1).Occurrence.Link; got != nil {
		t.Errorf("the page's link is %+v, want none", got)
	}
}

// The link is in the API's document as the three fields the app builds an address from, and its schema is held to the code by the
// document's own test.
func TestTheLinkNamesTheThreeThingsAnAddressIsBuiltFrom(t *testing.T) {
	encoded, err := json.Marshal(findings.SourceLink{Host: "github.com", Repository: "example/project", Commit: headCommit})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"host":"github.com","repository":"example/project","commit":"` + headCommit + `"}`; string(encoded) != want {
		t.Errorf("the link is %s, want %s", encoded, want)
	}
}
