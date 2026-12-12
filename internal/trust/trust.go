// Package trust is what a project trusts of CI: the bindings that name which workflow of which repository, run by
// which events, may submit a result to it, and the one function that holds a verified token to them.
//
// A binding is matched on what no one can rename or take over: the repository's id and its owner's, which the
// issuer signs, and never on the name the admin typed, which only displays. The workflow must be the repository's
// own: a reusable workflow of another repository, called from this one, carries the other's name in the token.
package trust

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/citrust"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

// MaxBindings is the most trust bindings a project holds.
const MaxBindings = 8

// Events are the workflow events a binding may list. pull_request_target is not one: it runs with the base
// repository's secrets on a pull request from a fork, so a job a stranger's change can reach must never be one a
// project trusts, and Match refuses it whatever a row says.
var Events = []string{"push", "pull_request", "workflow_dispatch", "schedule"}

// EventPullRequestTarget is the event no binding lists and no token of it is trusted for, which the token service
// refuses with a code of its own before it reads a binding.
const EventPullRequestTarget = "pull_request_target"

// forgeGitHub is the one forge this version reads tokens of, and the one the test forge stands in for.
const forgeGitHub = "github"

// Binding is what a project trusts of one CI workflow, under a name of its own.
type Binding struct {
	Name         string    `json:"name" doc:"The binding's name in the project: 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit."`
	Issuer       string    `json:"issuer" doc:"The issuer of the CI's tokens, one the platform trusts."`
	Repository   string    `json:"repository" doc:"The repository as <owner>/<name>, as the admin wrote it: it is shown and never matched, since a repository can be renamed."`
	RepositoryID int64     `json:"repositoryId" doc:"The repository's numeric id, which no rename or transfer changes: a token is matched on it."`
	OwnerID      int64     `json:"ownerId" doc:"The repository owner's numeric id: a token is matched on it too."`
	Workflow     string    `json:"workflow" doc:"The workflow's path in the repository, .github/workflows/<file>.yml or .yaml: a token is matched on the repository's own workflow at that path."`
	Events       []string  `json:"events" nullable:"false" doc:"The workflow events whose runs may submit: one to four of push, pull_request, workflow_dispatch and schedule."`
	CreatedAt    time.Time `json:"createdAt" doc:"When the binding was first written."`
	UpdatedAt    time.Time `json:"updatedAt" doc:"When it was last written."`
}

// BindingInput is what an admin writes of a binding, whose name is the path's. The schema lists no other member,
// so that a body with another is refused, as the platform's own columns are not an input.
type BindingInput struct {
	Issuer       string   `json:"issuer" doc:"The issuer of the CI's tokens: one of the issuers the list of bindings names, else 422 trust-binding.issuer-unknown."`
	Repository   string   `json:"repository" doc:"The repository as <owner>/<name>, which people read, else 422 trust-binding.repository-invalid. A token is matched on the ids and not on this."`
	RepositoryID int64    `json:"repositoryId" doc:"The repository's numeric id, a positive whole number, else 422 trust-binding.ids-invalid. On GitHub, gh api repos/<owner>/<name> --jq '.id, .owner.id' prints it and the owner's."`
	OwnerID      int64    `json:"ownerId" doc:"The repository owner's numeric id, a positive whole number."`
	Workflow     string   `json:"workflow" doc:"The workflow's path, .github/workflows/<file>.yml or .yaml, else 422 trust-binding.workflow-invalid. A reusable workflow of another repository never matches."`
	Events       []string `json:"events" nullable:"false" doc:"One to four of push, pull_request, workflow_dispatch and schedule, each once, else 422 trust-binding.events-invalid: pull_request_target never submits."`
}

// SubmissionRef is the newest run that CI submitted to a project.
type SubmissionRef struct {
	Run int       `json:"run" doc:"The run's number in the project."`
	At  time.Time `json:"at" doc:"When the platform received it."`
}

// Bindings is what a project trusts of CI, with what a workflow that submits a result is given: the platform's address
// and the project's slug.
type Bindings struct {
	Items          []Binding      `json:"items" nullable:"false" doc:"The project's bindings by name, at most 8."`
	Issuers        []string       `json:"issuers" nullable:"false" doc:"The issuers whose tokens the platform trusts, which a binding names one of."`
	SubmitURL      string         `json:"submitURL" doc:"The platform's address, which a workflow that submits a result is given."`
	Project        string         `json:"project" doc:"The project's slug, which a workflow that submits a result names."`
	LastSubmission *SubmissionRef `json:"lastSubmission,omitempty" doc:"The newest run CI submitted, absent while none did."`
}

// Match says whether a verified token is one the binding trusts: the token's issuer, repository id and owner id are
// the binding's, its event is one the binding lists and is not pull_request_target, and its job_workflow_ref is the
// binding's workflow path in the token's own repository, at the token's own ref.
//
// The repository's name is never compared, so a renamed repository still matches, and a workflow that a job of
// this repository called from another repository's reusable workflow does not: the token names that repository.
// A zero id is no id, so that a binding or claims that never had one match nothing.
func Match(b Binding, c citrust.Claims) bool {
	return b.RepositoryID > 0 && b.OwnerID > 0 &&
		c.Issuer == b.Issuer && c.RepositoryID == b.RepositoryID && c.OwnerID == b.OwnerID &&
		c.Event != EventPullRequestTarget && slices.Contains(b.Events, c.Event) &&
		c.JobWorkflowRef == c.Repository+"/"+b.Workflow+"@"+c.Ref
}

// ForgeOf is the forge a trusted issuer's tokens come from, and the host its repositories are on. GitHub's issuers are
// github.com's, the one every enterprise shares and the one of each enterprise, which is the same host with the
// enterprise's name for its path; any other is read as GitHub's tokens through the issuer's own host, which is how the
// test forge stands in for it.
func ForgeOf(issuer string) (forge, host string) {
	parsed, err := url.Parse(issuer)
	if err != nil {
		return forgeGitHub, ""
	}
	if parsed.Scheme == "https" && parsed.Host == githubIssuerHost {
		return forgeGitHub, "github.com"
	}
	return forgeGitHub, parsed.Host
}

// githubIssuerHost is the host of every issuer GitHub Actions has.
var githubIssuerHost = func() string {
	parsed, _ := url.Parse(config.GitHubIssuer)
	return parsed.Host
}()

var (
	nameShape       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	repositoryShape = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}/[A-Za-z0-9._-]{1,100}$`)
	workflowShape   = regexp.MustCompile(`^[.]github/workflows/[A-Za-z0-9._-]{1,100}[.]ya?ml$`)
)

// check holds a binding's name and what is written of it to the rules the table's own constraints hold the row
// to, in the words of each, and answers the first that is broken. issuers are the ones the platform trusts.
func check(name string, in BindingInput, issuers []string) *problem.Problem {
	switch {
	case !nameShape.MatchString(name):
		return nameInvalid()
	case !slices.Contains(issuers, in.Issuer):
		return issuerUnknown()
	case !ValidRepository(in.Repository):
		return repositoryInvalid()
	case in.RepositoryID <= 0 || in.OwnerID <= 0:
		return idsInvalid()
	case !workflowShape.MatchString(in.Workflow):
		return workflowInvalid()
	case !validEvents(in.Events):
		return eventsInvalid()
	}
	return nil
}

// ValidRepository says whether a repository is written as a forge names one: `owner/name`, each of letters, digits,
// dots, hyphens and underscores, and neither a dot nor two. A binding's repository is held to it, and so is the
// repository of the address a finding's page links to, so that the two rules are one.
func ValidRepository(repository string) bool {
	return repositoryShape.MatchString(repository) && !hasDotSegment(repository)
}

// hasDotSegment says whether a repository names its owner or itself by a dot or two, which no forge allows and a
// link built from it would read as a path.
func hasDotSegment(repository string) bool {
	return slices.ContainsFunc(strings.Split(repository, "/"), func(segment string) bool { return segment == "." || segment == ".." })
}

// validEvents says whether the events are one to four of Events, each once.
func validEvents(events []string) bool {
	if len(events) < 1 || len(events) > len(Events) {
		return false
	}
	for i, event := range events {
		if !slices.Contains(Events, event) || slices.Contains(events[:i], event) {
			return false
		}
	}
	return true
}

func notFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "trust-binding.not-found", "No trust binding of this name.")
}

func nameInvalid() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "trust-binding.name-invalid",
		"The name is 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit.")
}

func nameTaken() *problem.Problem {
	return problem.New(http.StatusPreconditionFailed, "trust-binding.name-taken",
		"A trust binding of this name exists: choose another name, or edit that one.")
}

func issuerUnknown() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "trust-binding.issuer-unknown", "The issuer is not one this platform trusts.")
}

func repositoryInvalid() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "trust-binding.repository-invalid", "The repository must read <owner>/<name>.")
}

func idsInvalid() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "trust-binding.ids-invalid",
		"The repository id and the owner id are positive whole numbers.")
}

func workflowInvalid() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "trust-binding.workflow-invalid",
		"The workflow must read .github/workflows/<file>.yml or .yaml.")
}

func eventsInvalid() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "trust-binding.events-invalid",
		"The events are one to four of push, pull_request, workflow_dispatch and schedule: pull_request_target never submits.")
}

func tooMany() *problem.Problem {
	return problem.New(http.StatusConflict, "trust-binding.too-many", fmt.Sprintf("A project holds at most %d trust bindings.", MaxBindings))
}

func projectNotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "project.not-found", "No such project.")
}
