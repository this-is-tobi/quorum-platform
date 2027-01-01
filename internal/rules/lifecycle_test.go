package rules_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/rules"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/tokens"
)

const (
	forgeWorkflow = ".github/workflows/quorum.yml"
	formType      = "application/x-www-form-urlencoded"
	grantType     = "urn:ietf:params:oauth:grant-type:token-exchange"
	idTokenType   = "urn:ietf:params:oauth:token-type:id_token"
)

// a push to main of example/project, every claim the forge writes set.
var pushToMain = oidctest.CIClaims{
	Repository: "example/project", Owner: "example", Workflow: forgeWorkflow, Ref: "refs/heads/main",
	SHA: strings.Repeat("a", 40), Event: "push", Actor: "octocat", RunnerEnvironment: "github-hosted",
	RepositoryID: 74, OwnerID: 65, RunID: 9001, RunAttempt: 1,
}

// serveForge is a CI forge on the loopback, whose issuer is its address.
func serveForge(t testing.TB) *oidctest.Provider {
	t.Helper()
	server := httptest.NewUnstartedServer(nil)
	forge, err := oidctest.NewProvider("http://"+server.Listener.Addr().String(), oidctest.Options{
		ClientID: "ci-forge", ClientSecret: "ci-forge-secret", RedirectURI: "https://platform.example.com/auth/callback",
		Users: []oidctest.User{{Subject: "unused", Name: "Unused", Email: "unused@example.com"}},
	})
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	server.Config.Handler = forge.Handler()
	server.Start()
	t.Cleanup(server.Close)
	return forge
}

// ciEnv is a platform whose project alpha trusts the workflow of example/project as a forge issues it, whose default branch is main,
// and whose admin sets its rule: the runs of a CI job reach it through the exchange, as a runner makes it.
type ciEnv struct {
	*env
	t     *testing.T
	forge *oidctest.Provider
	clock *platformtest.Clock
	admin *http.Cookie
	// adminPerson is the admin the cookie is the session of.
	adminPerson authn.Principal
	audience    string
	made        int
}

func newCIEnv(t *testing.T) *ciEnv {
	t.Helper()
	forge := serveForge(t)
	clock := platformtest.NewClockWithNanoseconds()
	e := &ciEnv{
		env: newEnvOf(t, platformtest.Options{Clock: clock.Now, CI: config.CI{Issuers: []string{forge.URL()}}}),
		t:   t, forge: forge, clock: clock,
	}
	e.audience = e.Config.PublicURL.String()
	e.admin, e.adminPerson = e.SignIn("ada", authz.Admin)
	e.trustTheForge("alpha")
	if rec := e.Do(http.MethodPatch, "/v1/projects/alpha", e.admin, `{"defaultBranch":"main"}`); rec.Code != http.StatusOK {
		t.Fatalf("setting the default branch answered %d %q, want 200", rec.Code, rec.Body)
	}
	return e
}

// trustTheForge adds to the project the binding that accepts the jobs of example/project, whatever event started them.
func (e *ciEnv) trustTheForge(project string) {
	e.t.Helper()
	binding, err := json.Marshal(map[string]any{
		"issuer": e.forge.URL(), "repository": "example/project", "repositoryId": 74, "ownerId": 65,
		"workflow": forgeWorkflow, "events": []string{"push", "pull_request", "workflow_dispatch", "schedule"},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	if rec := e.Do(http.MethodPut, "/v1/projects/"+project+"/trust-bindings/ci", e.admin, string(binding)); rec.Code != http.StatusCreated {
		e.t.Fatalf("adding the binding to %s answered %d %q, want 201", project, rec.Code, rec.Body)
	}
}

// setRule sets the project's rule as its admin does, to resolve after n complete runs, or to none when n is 0.
func (e *ciEnv) setRule(n int) {
	e.t.Helper()
	body := `{"resolveAfterRuns":null}`
	if n > 0 {
		body = fmt.Sprintf(`{"resolveAfterRuns":%d}`, n)
	}
	if rec := e.Do(http.MethodPut, "/v1/projects/alpha/rules", e.admin, body); rec.Code != http.StatusOK {
		e.t.Fatalf("setting the rule to %s answered %d %q, want 200", body, rec.Code, rec.Body)
	}
}

// exchange is the submit token a CI job of alpha gets for the forge's token of a push to main, changed by the claims' edit, as a
// runner asks for it.
func (e *ciEnv) exchange(claimsEdit func(*oidctest.CIClaims)) string {
	e.t.Helper()
	return e.exchangeFor("alpha", claimsEdit)
}

// exchangeFor is exchange for a project of the platform.
func (e *ciEnv) exchangeFor(project string, claimsEdit func(*oidctest.CIClaims)) string {
	e.t.Helper()
	claims := pushToMain
	claims.Audience, claims.IssuedAt = e.audience, e.clock.Now()
	if claimsEdit != nil {
		claimsEdit(&claims)
	}
	raw, err := e.forge.CIToken(claims)
	if err != nil {
		e.t.Fatal(err)
	}
	form := url.Values{
		"grant_type": {grantType}, "subject_token": {raw}, "subject_token_type": {idTokenType},
		"audience": {e.audience}, "resource": {e.audience + "/v1/projects/" + project},
	}
	rec := e.DoWith(http.MethodPost, "/v1/token", nil, form.Encode(), http.Header{"Content-Type": {formType}})
	if rec.Code != http.StatusOK {
		e.t.Fatalf("the exchange answered %d %q, want 200", rec.Code, rec.Body)
	}
	var answer tokens.Answer
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		e.t.Fatal(err)
	}
	// The next exchange is a second later, as the source's allowance counts it.
	e.clock.Advance(time.Second)
	return answer.AccessToken
}

// post is a result posted to alpha with a submit token as a bearer, as a CI job does.
func (e *ciEnv) post(token string, body []byte) *httptest.ResponseRecorder {
	return e.postTo("alpha", token, body)
}

func (e *ciEnv) postTo(project, token string, body []byte) *httptest.ResponseRecorder {
	return e.DoWith(http.MethodPost, "/v1/projects/"+project+"/runs", nil, string(body), http.Header{"Authorization": {"Bearer " + token}})
}

// numberOf is the number of the run an upload made.
func numberOf(t testing.TB, rec *httptest.ResponseRecorder) int {
	t.Helper()
	if rec.Code != http.StatusCreated {
		t.Fatalf("the upload answered %d %q, want 201", rec.Code, rec.Body)
	}
	var outcome ingest.Outcome
	if err := json.Unmarshal(rec.Body.Bytes(), &outcome); err != nil {
		t.Fatal(err)
	}
	return outcome.Run.Number
}

// submit is a CI job's submission of a result, whose claims are a push to main's, changed by the edit. It returns the run's number.
func (e *ciEnv) submit(body []byte, claimsEdit func(*oidctest.CIClaims)) int {
	e.t.Helper()
	return numberOf(e.t, e.post(e.exchange(claimsEdit), body))
}

// next is the n of the next result, so that none is the bytes of another.
func (e *ciEnv) next() int {
	e.made++
	return e.made
}

// run submits a result that holds the verdicts, edited as the edits say, by a job whose claims the edit changes from a push to main.
// Unless the edits say otherwise it reviewed the fixture's file whole, so that a verdict it lacks is a finding it does not see.
func (e *ciEnv) run(claimsEdit func(*oidctest.CIClaims), edits []func(d map[string]any), verdicts ...map[string]any) int {
	e.t.Helper()
	return e.submit(result(e.t, e.next(), edits, verdicts...), claimsEdit)
}

// push is a push to main that finds the verdicts and reviewed the file whole.
func (e *ciEnv) push(verdicts ...map[string]any) int {
	e.t.Helper()
	return e.run(nil, nil, verdicts...)
}

// pushNotReviewingTheFile is a push to main that lists another file alone: its silence about a finding of the file is no evidence.
func (e *ciEnv) pushNotReviewingTheFile() int {
	e.t.Helper()
	return e.run(nil, []func(d map[string]any){listing("src/other.ts")})
}

// uploaded is a person's upload of a result that holds the verdicts: it reviewed the file whole, and it is no run of CI.
func (e *ciEnv) uploaded(verdicts ...map[string]any) int {
	e.t.Helper()
	rec := e.Do(http.MethodPost, "/v1/projects/alpha/runs", e.triager, string(result(e.t, e.next(), nil, verdicts...)))
	return numberOf(e.t, rec)
}

// onPullRequest, onBranch and asEvent are the claims of a job that is not a push to main.
func onPullRequest(c *oidctest.CIClaims) {
	c.Event, c.Ref = "pull_request", "refs/pull/7/merge"
}

func onBranch(name string) func(*oidctest.CIClaims) {
	return func(c *oidctest.CIClaims) { c.Ref = "refs/heads/" + name }
}

func asEvent(event string) func(*oidctest.CIClaims) {
	return func(c *oidctest.CIClaims) { c.Event = event }
}

// lifecycleDecision is a decision of the lifecycle axis as the page of a finding lists it.
type lifecycleDecision struct {
	ID          uuid.UUID  `json:"id"`
	Axis        string     `json:"axis"`
	Value       string     `json:"value"`
	DeciderType string     `json:"deciderType"`
	Supersedes  *uuid.UUID `json:"supersedes"`
	Decider     struct {
		Name string `json:"name"`
	} `json:"decider"`
	After    int    `json:"after"`
	Branch   string `json:"branch"`
	Absences []seen `json:"absences"`
	FoundIn  int    `json:"foundIn"`
}

// seen is a run that did not see a finding, and the file it reviewed whole.
type seen struct {
	Run  int    `json:"run"`
	File string `json:"file"`
}

// lifecycleOf is what the page of a finding says of its lifecycle and the decisions of that axis, the oldest first.
func (e *env) lifecycleOf(finding int) (string, []lifecycleDecision) {
	e.T.Helper()
	rec := e.Do(http.MethodGet, fmt.Sprintf("/v1/projects/alpha/findings/%d", finding), e.viewer, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the page of finding %d answered %d %q", finding, rec.Code, rec.Body)
	}
	var page struct {
		Lifecycle string              `json:"lifecycle"`
		Decisions []lifecycleDecision `json:"decisions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		e.T.Fatal(err)
	}
	var chain []lifecycleDecision
	for _, d := range slices.Backward(page.Decisions) {
		if d.Axis == "lifecycle" {
			chain = append(chain, d)
		}
	}
	return page.Lifecycle, chain
}

// decideLifecycle is a triager's decision of a finding's lifecycle, which follows the decision given, if any.
func (e *env) decideLifecycle(finding int, value string, follows *uuid.UUID) lifecycleDecision {
	e.T.Helper()
	body := fmt.Sprintf(`{"axis":"lifecycle","value":%q}`, value)
	if follows != nil {
		body = fmt.Sprintf(`{"axis":"lifecycle","value":%q,"follows":%q}`, value, *follows)
	}
	rec := e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", finding), e.triager, body)
	if rec.Code != http.StatusCreated {
		e.T.Fatalf("deciding the lifecycle of finding %d answered %d %q, want 201", finding, rec.Code, rec.Body)
	}
	var made lifecycleDecision
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
		e.T.Fatal(err)
	}
	return made
}

// requireOpen holds the finding open, with no decision of its lifecycle.
func (e *env) requireOpen(finding int, after string) {
	e.T.Helper()
	if state, chain := e.lifecycleOf(finding); state != "open" || len(chain) != 0 {
		e.T.Errorf("finding %d is %s with %+v after %s, want open with no decision of its lifecycle", finding, state, chain, after)
	}
}

// requireResolvedByTheRule holds the finding resolved by one decision of the rule, which is the first of its lifecycle, and returns it.
func (e *env) requireResolvedByTheRule(finding int, after string) lifecycleDecision {
	e.T.Helper()
	state, chain := e.lifecycleOf(finding)
	if state != "resolved" || len(chain) != 1 {
		e.T.Fatalf("finding %d is %s with %+v after %s, want resolved by one decision", finding, state, chain, after)
	}
	d := chain[0]
	if d.Value != "resolved" || d.DeciderType != "rule" || d.Supersedes != nil || d.Decider.Name != "" {
		e.T.Errorf("the decision is %+v, want a resolved of a rule that follows none and names no person", d)
	}
	return d
}

func runsOf(absences []seen) []int {
	runs := make([]int, len(absences))
	for i, a := range absences {
		runs[i] = a.Run
	}
	return runs
}

func TestARuleResolvesAfterNCompleteRuns(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	if found := e.push(verdict(t, first)); found != 1 {
		t.Fatalf("the first push is run %d, want 1", found)
	}

	e.push()
	e.push()
	e.requireOpen(1, "two complete runs that do not see it")
	if got := e.listed("status:open+judgement:all"); !slices.Equal(got, []int{1}) {
		t.Errorf("the queue lists %v after two runs, want finding 1 still in it", got)
	}

	third := e.push()
	d := e.requireResolvedByTheRule(1, "three complete runs that do not see it")
	if d.After != 3 || d.Branch != "main" || !slices.Equal(runsOf(d.Absences), []int{2, 3, third}) {
		t.Errorf("the decision's facts are after %d on %q, not seen in %v, want 3 on main, runs 2, 3 and %d", d.After, d.Branch, runsOf(d.Absences), third)
	}
	if got := e.listed("status:open+judgement:all"); len(got) != 0 {
		t.Errorf("the queue lists %v once the rule resolved the finding, want none", got)
	}
	if got := e.listed("status:resolved+judgement:all"); !slices.Equal(got, []int{1}) {
		t.Errorf("the resolved findings are %v, want finding 1", got)
	}

	// A fourth run changes nothing: the finding is resolved already, and the rule writes no second decision.
	e.push()
	e.requireResolvedByTheRule(1, "a fourth run")
}

func TestARuleResolvesAFindingWhoseAbsencesFallOnBothSidesOfAChunkOfTheWalk(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))
	// The walk back from run 121 reads the 100 counting runs 120 to 21, and then the 20 runs 20 to 1: the runs that reviewed the file
	// whole are the last of the first chunk and the first of the second, between runs that say nothing of it.
	for range 18 {
		e.pushNotReviewingTheFile()
	}
	e.push()
	e.push()
	for range 99 {
		e.pushNotReviewingTheFile()
	}
	e.requireOpen(1, "two complete runs, 20 and 21, and a hundred runs that did not review the file")

	last := e.push()

	d := e.requireResolvedByTheRule(1, "three complete runs, two of them a chunk away from the third")
	if want := []int{20, 21, last}; last != 121 || !slices.Equal(runsOf(d.Absences), want) {
		t.Errorf("the finding was not seen in %v after run %d, want runs %v of run 121: the runs 20 and 21 are on either side of the chunk's end", runsOf(d.Absences), last, want)
	}
}

func TestANoEvidenceRunNeitherCountsNorResets(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))

	two := e.push()
	e.pushNotReviewingTheFile()
	four := e.push()
	e.requireOpen(1, "two complete runs and one that did not review the file")

	five := e.push()
	d := e.requireResolvedByTheRule(1, "three complete runs and one that did not review the file")
	if want := []int{two, four, five}; !slices.Equal(runsOf(d.Absences), want) {
		t.Errorf("the finding was not seen in %v, want %v: the run that reviewed another file is no absence, and no reset", runsOf(d.Absences), want)
	}
}

func TestAFoundRunResets(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))
	e.push()
	e.push()

	// Run 4 finds it again, which starts the count over.
	e.push(verdict(t, first))
	e.push()
	e.push()
	e.requireOpen(1, "two complete runs after it was found again")

	seventh := e.push()
	d := e.requireResolvedByTheRule(1, "three complete runs after it was found again")
	if want := []int{5, 6, seventh}; !slices.Equal(runsOf(d.Absences), want) {
		t.Errorf("the finding was not seen in %v, want %v: the runs before it was found again do not count", runsOf(d.Absences), want)
	}
}

func TestARunThatIsNoRunOfCIFindingItResetsTheCountToo(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))
	e.push()
	e.push()
	// A person's upload and a pull request's run find the finding between runs that count: since it was last found, no run that
	// counts has said it is gone.
	e.uploaded(verdict(t, first))
	e.push()
	e.push()
	e.requireOpen(1, "two complete runs after an upload found it")
	e.run(onPullRequest, nil, verdict(t, first))
	e.push()
	e.push()
	e.requireOpen(1, "two complete runs after a pull request found it")

	e.push()
	d := e.requireResolvedByTheRule(1, "three complete runs after a pull request found it")
	if want := []int{8, 9, 10}; !slices.Equal(runsOf(d.Absences), want) {
		t.Errorf("the finding was not seen in %v, want %v", runsOf(d.Absences), want)
	}
}

func TestAnUploadNeverCounts(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))

	for range 4 {
		e.uploaded()
	}
	e.requireOpen(1, "four uploads that do not see it")

	e.push()
	e.push()
	e.requireOpen(1, "two runs of CI after four uploads")
	e.push()
	d := e.requireResolvedByTheRule(1, "three runs of CI after four uploads")
	if want := []int{6, 7, 8}; !slices.Equal(runsOf(d.Absences), want) {
		t.Errorf("the finding was not seen in %v, want %v: the uploads are no absence", runsOf(d.Absences), want)
	}
}

func TestAPullRequestRunNeverCounts(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))

	for range 4 {
		e.run(onPullRequest, nil)
	}

	e.requireOpen(1, "four pull request runs that do not see it")
}

func TestAPushToAnotherBranchNeverCounts(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))

	for range 4 {
		e.run(onBranch("feature"), nil)
	}

	e.requireOpen(1, "four pushes to another branch that do not see it")
}

func TestAScheduledAndAManuallyStartedRunCountAsAPushDoes(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))

	e.run(asEvent("schedule"), nil)
	e.run(asEvent("workflow_dispatch"), nil)
	e.requireOpen(1, "a scheduled and a manual run")

	e.push()
	e.requireResolvedByTheRule(1, "a scheduled, a manual and a push run")
}

func TestAProjectWithNoRuleResolvesNothing(t *testing.T) {
	e := newCIEnv(t)
	e.push(verdict(t, first))
	for range 5 {
		e.push()
	}
	e.requireOpen(1, "five complete runs of a project with no rule")

	e.setRule(2)
	e.setRule(0)
	e.push()
	e.requireOpen(1, "a run after the rule was turned off")
}

func TestAResolvedFindingFoundAgainIsReopenedByTheRule(t *testing.T) {
	for _, tc := range []struct {
		name string
		find func(e *ciEnv) int
	}{
		{"a push to main", func(e *ciEnv) int { return e.push(verdict(e.t, first)) }},
		{"a pull request's run", func(e *ciEnv) int { return e.run(onPullRequest, nil, verdict(e.t, first)) }},
		{"a person's upload", func(e *ciEnv) int { return e.uploaded(verdict(e.t, first)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCIEnv(t)
			e.setRule(2)
			e.push(verdict(t, first))
			e.push()
			e.push()
			resolved := e.requireResolvedByTheRule(1, "two complete runs")

			again := tc.find(e)

			state, chain := e.lifecycleOf(1)
			if state != "open" || len(chain) != 2 {
				t.Fatalf("finding 1 is %s with %+v after run %d found it again, want open, with the rule's resolution and its reopening", state, chain, again)
			}
			reopened := chain[1]
			if reopened.Value != "open" || reopened.DeciderType != "rule" || reopened.Supersedes == nil || *reopened.Supersedes != resolved.ID ||
				reopened.FoundIn != again || reopened.Decider.Name != "" || reopened.After != 0 || len(reopened.Absences) != 0 {
				t.Errorf("the reopening is %+v, want an open of a rule that follows the resolution, found again in run %d", reopened, again)
			}
			if got := e.listed("status:open+judgement:all"); !slices.Equal(got, []int{1}) {
				t.Errorf("the queue lists %v, want finding 1 back in it", got)
			}
		})
	}
}

// requireChain holds the finding in the state, with as many decisions of its lifecycle, and returns them, the oldest first.
func (e *env) requireChain(finding int, state string, decisions int, after string) []lifecycleDecision {
	e.T.Helper()
	got, chain := e.lifecycleOf(finding)
	if got != state || len(chain) != decisions {
		e.T.Fatalf("finding %d is %s with %+v after %s, want %s with %d decisions of its lifecycle", finding, got, chain, after, state, decisions)
	}
	return chain
}

func TestARuleNeverResolvesAgainWithAnAbsenceItUsedAlready(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))
	e.push()
	e.push()
	e.push()
	resolved := e.requireResolvedByTheRule(1, "three complete runs that do not see it")
	if want := []int{2, 3, 4}; !slices.Equal(runsOf(resolved.Absences), want) {
		t.Fatalf("the finding was not seen in %v, want %v", runsOf(resolved.Absences), want)
	}

	// A person reopens it. The three runs that did not see it have been said, and the rule counts the runs after them.
	reopened := e.decideLifecycle(1, "open", &resolved.ID)
	e.push()
	e.push()
	e.requireChain(1, "open", 2, "a person reopened it and two complete runs that do not see it")

	seventh := e.push()
	chain := e.requireChain(1, "resolved", 3, "a person reopened it and three complete runs that do not see it")
	again := chain[2]
	if again.Value != "resolved" || again.DeciderType != "rule" || again.Supersedes == nil || *again.Supersedes != reopened.ID || again.After != 3 {
		t.Errorf("the third decision is %+v, want a resolved of the rule that follows the person's reopening, after 3", again)
	}
	if want := []int{5, 6, seventh}; !slices.Equal(runsOf(again.Absences), want) {
		t.Errorf("the finding was not seen in %v, want %v: the runs the first resolution used do not count again", runsOf(again.Absences), want)
	}
}

func TestARunThatIsNoEvidenceAfterAReopeningNeitherCountsNorResets(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))
	e.push()
	e.push()
	e.push()
	resolved := e.requireResolvedByTheRule(1, "three complete runs that do not see it")
	e.decideLifecycle(1, "open", &resolved.ID)

	five := e.push()
	e.pushNotReviewingTheFile()
	seven := e.push()
	e.requireChain(1, "open", 2, "two complete runs and one that did not review the file")

	eight := e.push()
	chain := e.requireChain(1, "resolved", 3, "three complete runs and one that did not review the file")
	if want := []int{five, seven, eight}; !slices.Equal(runsOf(chain[2].Absences), want) {
		t.Errorf("the finding was not seen in %v, want %v", runsOf(chain[2].Absences), want)
	}
}

func TestAPersonsReopeningOfAPersonsResolutionKeepsTheCountAsItWas(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(2)
	e.push(verdict(t, first))
	second := e.push()
	resolvedByAPerson := e.decideLifecycle(1, "resolved", nil)
	e.decideLifecycle(1, "open", &resolvedByAPerson.ID)

	third := e.push()
	chain := e.requireChain(1, "resolved", 3, "a person resolved and reopened it, and a complete run that does not see it")
	if want := []int{second, third}; !slices.Equal(runsOf(chain[2].Absences), want) || chain[2].DeciderType != "rule" {
		t.Errorf("the last decision is %+v, want the rule's, not seen in %v: no resolution of the rule's is in the chain, so the count is of the runs since the finding was found", chain[2], want)
	}
}

func TestAFindingThatAPersonResolvedIsNeverReopenedByTheRule(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(2)
	e.push(verdict(t, first))
	e.decideLifecycle(1, "resolved", nil)

	e.push(verdict(t, first))

	state, chain := e.lifecycleOf(1)
	if state != "resolved" || len(chain) != 1 || chain[0].DeciderType != "person" {
		t.Errorf("finding 1 is %s with %+v, want it left as the person resolved it: the rule reopens what it resolved alone", state, chain)
	}
}

func TestARunReadLateThatFoundTheFindingBeforeTheRuleResolvedItReopensNothing(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(2)
	e.push(verdict(t, first))
	// Run 2 is of a release the platform does not hold yet: it is kept and not read, and it finds the finding.
	late := result(t, e.next(), []func(d map[string]any){func(d map[string]any) { d["meta"].(map[string]any)["version"] = "9.0.0" }}, verdict(t, first))
	if rec := e.post(e.exchange(nil), late); rec.Code != http.StatusAccepted {
		t.Fatalf("run 2 answered %d %q, want 202", rec.Code, rec.Body)
	}
	e.push()
	e.push()
	resolved := e.requireResolvedByTheRule(1, "two complete runs, while run 2 waits")
	if want := []int{3, 4}; !slices.Equal(runsOf(resolved.Absences), want) {
		t.Errorf("the finding was not seen in %v, want %v", runsOf(resolved.Absences), want)
	}

	deps := ingest.Deps{
		Store: e.Store, Contracts: platformtest.ContractsHolding(t, "9.0.0"), Limit: 1 << 20,
		AfterRead: []ingest.AfterRead{rules.Resolve},
	}
	if err := ingest.ReadPending(context.Background(), deps); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	state, chain := e.lifecycleOf(1)
	if state != "resolved" || len(chain) != 1 {
		t.Errorf("finding 1 is %s with %+v after run 2 was read, want it still resolved: run 2 is older than the runs that did not see it", state, chain)
	}
}

func TestEachAbsenceIsInTheDecisionsEvidence(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(3)
	e.push(verdict(t, first))
	e.push()
	e.push()
	e.push()

	var rule, decider uuid.UUID
	var raw string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&rule}, "select id from lifecycle_rules")
		o.Scan([]any{&decider, &raw}, "select decider_id, evidence::text from decisions where axis = 'lifecycle'")
	})

	if decider != rule {
		t.Errorf("the decision's decider is %s, want the rule %s", decider, rule)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("the evidence %s: %v", raw, err)
	}
	want := map[string]any{"after": 3.0, "branch": "main", "absences": []any{
		map[string]any{"run": 2.0, "file": theFile}, map[string]any{"run": 3.0, "file": theFile}, map[string]any{"run": 4.0, "file": theFile},
	}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the evidence is %s, want %v", raw, want)
	}

	// The reopening keeps the run that found the finding, and the rule that resolved it decides it.
	e.push(verdict(t, first))
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&decider, &raw}, "select decider_id, evidence::text from decisions where axis = 'lifecycle' and value = 'open'")
	})
	if decider != rule || raw != `{"foundIn": 5}` {
		t.Errorf("the reopening is decided by %s with the evidence %s, want the rule %s and {\"foundIn\": 5}", decider, raw, rule)
	}
}

func TestTheDecisionKeepsTheBranchAndTheCountItReadWhenTheyChange(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(2)
	e.push(verdict(t, first), verdict(t, second))
	e.push(verdict(t, second))
	e.push(verdict(t, second))
	e.requireResolvedByTheRule(1, "two complete runs")

	// The branch is renamed and the count changed: what the decision says of itself does not.
	if rec := e.Do(http.MethodPatch, "/v1/projects/alpha", e.admin, `{"defaultBranch":"trunk"}`); rec.Code != http.StatusOK {
		t.Fatalf("renaming the branch answered %d %q", rec.Code, rec.Body)
	}
	e.setRule(5)

	_, chain := e.lifecycleOf(1)
	if len(chain) != 1 || chain[0].After != 2 || chain[0].Branch != "main" {
		t.Errorf("the decision is %+v, want it to say after 2 on main, as it read them", chain)
	}
}

func TestARuleNeverResolvesAFindingWhoseAliasTheRunFound(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(2)
	other := func(v map[string]any) { v["function"] = "other" }
	e.push(verdict(t, first), verdict(t, second, other))
	// A person confirmed that the second finding is the first one, edited: the first is the canonical finding.
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set merged_into = (select id from findings where number = 1), merged_at = now() where number = 2`)
	})

	// Every run after finds the alias's fingerprint alone, which is the edited code: the canonical finding is found in each of them.
	for range 4 {
		e.push(verdict(t, second, other))
	}

	e.requireOpen(1, "four runs that found its alias")
	if state, chain := e.lifecycleOf(2); state != "open" || len(chain) != 0 {
		t.Errorf("the alias is %s with %+v, want no decision of the rule on an alias", state, chain)
	}
	var onAliases int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&onAliases}, `select count(*) from decisions d join findings f on f.id = d.finding_id
			where d.decider_type = 'rule' and f.merged_into is not null`)
	})
	if onAliases != 0 {
		t.Errorf("%d decisions of a rule are on an alias, want none", onAliases)
	}
}

func TestAFindingFoundThroughItsAliasIsReopened(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(2)
	other := func(v map[string]any) { v["function"] = "other" }
	e.push(verdict(t, first), verdict(t, second, other))
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set merged_into = (select id from findings where number = 1), merged_at = now() where number = 2`)
	})
	e.push()
	e.push()
	e.requireResolvedByTheRule(1, "two complete runs that found neither it nor its alias")

	// Run 4 finds the alias's fingerprint: that is the canonical finding, found again.
	again := e.push(verdict(t, second, other))

	state, chain := e.lifecycleOf(1)
	if state != "open" || len(chain) != 2 || chain[1].DeciderType != "rule" || chain[1].FoundIn != again {
		t.Errorf("finding 1 is %s with %+v, want it reopened by the rule for run %d, which found its alias", state, chain, again)
	}
}

func TestARuleResolvesASuppressedFindingAndAJudgedOne(t *testing.T) {
	e := newCIEnv(t)
	e.setRule(2)
	e.push(verdict(t, first))
	suppression := e.suppress(1, "row")
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", e.triager, `{"axis":"judgement","value":"true"}`); rec.Code != http.StatusCreated {
		t.Fatalf("judging the finding answered %d %q", rec.Code, rec.Body)
	}

	e.push()
	e.push()

	e.requireResolvedByTheRule(1, "two complete runs, whose finding is suppressed and judged")
	if page := e.pageOf(1); page.Suppression.Value != "suppressed" {
		t.Errorf("the suppression is %q after the rule resolved the finding, want it kept: the axes are independent", page.Suppression.Value)
	}
	if chain := e.suppressionDecisions(1); len(chain) != 1 || chain[0].ID != suppression.ID {
		t.Errorf("the suppression chain is %+v, want the person's decision alone", chain)
	}
}

func TestARuleSkipsAFindingAPersonDecidesTheLifecycleOfAtTheSameTime(t *testing.T) {
	for _, tc := range []struct {
		name string
		// held says whether the lifecycle of the first finding holds a decision, a person's resolving and reopening of it.
		held bool
	}{
		{"a finding whose lifecycle holds a decision", true},
		{"a finding whose lifecycle holds none", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCIEnv(t)
			e.setRule(2)
			e.push(verdict(t, first), verdict(t, second))
			var follows any
			if tc.held {
				resolved := e.decideLifecycle(1, "resolved", nil)
				follows = e.decideLifecycle(1, "open", &resolved.ID).ID
			}
			e.push()
			body := result(t, e.next(), nil)
			token := e.exchange(nil)

			// A person resolves the first finding: their decision is written and not yet committed, so that the read of the run, which
			// sees the same chain, waits to write the rule's decision after the same decision, or as the first of the chain.
			ctx := context.Background()
			tx, err := e.DB.Connect(t, e.DB.AppConfig).Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tx.Rollback(ctx) })
			if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", e.Store.Org().String()); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, `insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id, supersedes, created_at)
				select app_org(), f.id, 'lifecycle', 'resolved', 'person', $1::uuid, $2::uuid, now() from findings f where f.number = 1`,
				e.person.ID, follows); err != nil {
				t.Fatalf("the person's decision: %v", err)
			}
			upload := make(chan int, 1)
			go func() { upload <- e.post(token, body).Code }()
			super := e.DB.Super(t)
			platformtest.WaitFor(t, func() bool {
				var waiting int
				if err := super.QueryRow(ctx, "select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and query like '%insert into decisions%'",
					e.DB.Name).Scan(&waiting); err != nil {
					t.Fatal(err)
				}
				return waiting == 1
			})
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}

			if code := <-upload; code != http.StatusCreated {
				t.Fatalf("the upload answered %d, want 201: a person's decision at the same time skips the finding, and fails nothing", code)
			}
			state, chain := e.lifecycleOf(1)
			want := 1
			if tc.held {
				want = 3
			}
			if state != "resolved" || len(chain) != want || chain[len(chain)-1].DeciderType != "person" {
				t.Errorf("finding 1 is %s with %+v, want the person's resolving to be the last of %d decisions, the rule having skipped it", state, chain, want)
			}
			for _, d := range chain {
				if d.DeciderType == "rule" {
					t.Errorf("finding 1 holds a decision of the rule: %+v", d)
				}
			}
			e.requireResolvedByTheRule(2, "the same two complete runs: only the finding a person decided is skipped")
		})
	}
}

func TestACountingRunIsOneOfCIOnTheDefaultBranchByAPushAScheduleOrADispatch(t *testing.T) {
	ci := func(ref, event string) ingest.ReadRun {
		return ingest.ReadRun{Provenance: "ci", Claims: &ingest.CIClaims{Ref: ref, Event: event}}
	}
	for _, tc := range []struct {
		name   string
		run    ingest.ReadRun
		branch string
		want   bool
	}{
		{"a push to the default branch", ci("refs/heads/main", "push"), "main", true},
		{"a scheduled run on it", ci("refs/heads/main", "schedule"), "main", true},
		{"a manual run on it", ci("refs/heads/main", "workflow_dispatch"), "main", true},
		{"a pull request's run", ci("refs/pull/7/merge", "pull_request"), "main", false},
		{"a pull request that names the branch", ci("refs/heads/main", "pull_request"), "main", false},
		{"a pull_request_target run", ci("refs/heads/main", "pull_request_target"), "main", false},
		{"a push to another branch", ci("refs/heads/feature", "push"), "main", false},
		{"a branch that starts with the default branch's name", ci("refs/heads/main-2", "push"), "main", false},
		{"a tag of the same name", ci("refs/tags/main", "push"), "main", false},
		{"a project with no default branch", ci("refs/heads/", "push"), "", false},
		{"an upload", ingest.ReadRun{Provenance: "upload"}, "main", false},
		{"an upload that carries claims", ingest.ReadRun{Provenance: "upload", Claims: &ingest.CIClaims{Ref: "refs/heads/main", Event: "push"}}, "main", false},
		{"a CI run that kept no claims", ingest.ReadRun{Provenance: "ci"}, "main", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rules.Counts(tc.run, tc.branch); got != tc.want {
				t.Errorf("Counts is %v, want %v", got, tc.want)
			}
		})
	}
}

// What a rule resolved of the findings a run holds is read in the transaction that wrote the run's rows, which no statistics
// count: the read is linear whatever the planner is told.
func TestTheReopeningReadsEachFindingOfARunOnce(t *testing.T) {
	const findings = 1000
	for _, tc := range []struct {
		name, table string
		misstate    bool
	}{
		{name: "on rows never analyzed", table: "findings"},
		{name: "on statistics that say the decisions are few", table: "decisions", misstate: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := dbtest.New(t)
			if tc.misstate {
				d.Misstate(t, "decisions", 1, 100_000)
			}
			tx := d.Unanalyzed(t)
			_, second := dbtest.Reviewed(t, tx, dbtest.Findings{Both: findings})
			if _, err := tx.Exec(context.Background(), `insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id, evidence)
				select app_org(), id, 'lifecycle', 'resolved', 'rule', gen_random_uuid(), '{"absences": [{"run": 1}]}'
				from findings`); err != nil {
				t.Fatal(err)
			}

			var found []db.RuleResolvedFoundRow
			visited := dbtest.Visited(t, tx, func(q *db.Queries) (err error) {
				found, err = q.RuleResolvedFound(context.Background(), db.RuleResolvedFoundParams{RunID: second, Number: 2})
				return err
			})

			if len(found) != findings {
				t.Errorf("the run found %d findings a rule resolved, want %d", len(found), findings)
			}
			if visited[tc.table] > 4*findings {
				t.Errorf("the read visited %d rows of %s for a run of %d findings, want at most four each", visited[tc.table], tc.table, findings)
			}
		})
	}
}
