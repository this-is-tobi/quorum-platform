package trust_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/citrust"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/trust"
)

const issuer = "https://ci.example.com/oidc"

// binding is the one a project holds: the workflow of example/project that quorum's review runs in.
func binding() trust.Binding {
	return trust.Binding{
		Name: "ci", Issuer: issuer, Repository: "example/project", RepositoryID: 74, OwnerID: 65,
		Workflow: ".github/workflows/quorum.yml", Events: []string{"push", "pull_request"},
	}
}

// claims are what the issuer's token says of a push to main of the repository the binding names.
func claims() citrust.Claims {
	return citrust.Claims{
		Issuer: issuer, Repository: "example/project", Owner: "example", RepositoryID: 74, OwnerID: 65,
		Ref: "refs/heads/main", Event: "push",
		Workflow:       "example/project/.github/workflows/quorum.yml@refs/heads/main",
		JobWorkflowRef: "example/project/.github/workflows/quorum.yml@refs/heads/main",
	}
}

func TestMatchHoldsToTheImmutableClaims(t *testing.T) {
	tests := []struct {
		name   string
		change func(*trust.Binding, *citrust.Claims)
		want   bool
	}{
		{"the claims as given", func(*trust.Binding, *citrust.Claims) {}, true},
		{"a pull request, which the binding lists", func(_ *trust.Binding, c *citrust.Claims) {
			c.Event = "pull_request"
			c.Ref = "refs/pull/231/merge"
			c.JobWorkflowRef = "example/project/.github/workflows/quorum.yml@refs/pull/231/merge"
		}, true},
		{"a repository that was renamed, with the same ids and its own workflow", func(_ *trust.Binding, c *citrust.Claims) {
			c.Repository = "example/renamed"
			c.JobWorkflowRef = "example/renamed/.github/workflows/quorum.yml@refs/heads/main"
		}, true},
		{"another repository id", func(_ *trust.Binding, c *citrust.Claims) { c.RepositoryID = 75 }, false},
		{"another owner id", func(_ *trust.Binding, c *citrust.Claims) { c.OwnerID = 66 }, false},
		{"a name that another repository took over, with its own ids", func(_ *trust.Binding, c *citrust.Claims) {
			c.RepositoryID, c.OwnerID = 9000, 9001
		}, false},
		{"an event the binding does not list", func(_ *trust.Binding, c *citrust.Claims) { c.Event = "schedule" }, false},
		{"pull_request_target", func(_ *trust.Binding, c *citrust.Claims) { c.Event = "pull_request_target" }, false},
		{"pull_request_target, even where the row lists it", func(b *trust.Binding, c *citrust.Claims) {
			b.Events = append(b.Events, "pull_request_target")
			c.Event = "pull_request_target"
		}, false},
		{"a reusable workflow of another repository", func(_ *trust.Binding, c *citrust.Claims) {
			c.JobWorkflowRef = "other/shared/.github/workflows/quorum.yml@refs/heads/main"
		}, false},
		{"another workflow of the repository", func(_ *trust.Binding, c *citrust.Claims) {
			c.JobWorkflowRef = "example/project/.github/workflows/other.yml@refs/heads/main"
		}, false},
		{"a workflow run at another ref than the token's", func(_ *trust.Binding, c *citrust.Claims) {
			c.JobWorkflowRef = "example/project/.github/workflows/quorum.yml@refs/heads/other"
		}, false},
		{"a workflow ref with nothing after the path", func(_ *trust.Binding, c *citrust.Claims) {
			c.JobWorkflowRef = "example/project/.github/workflows/quorum.yml"
		}, false},
		{"another issuer", func(_ *trust.Binding, c *citrust.Claims) { c.Issuer = "https://other.example.com" }, false},
		{"no event", func(_ *trust.Binding, c *citrust.Claims) { c.Event = "" }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, c := binding(), claims()
			tt.change(&b, &c)

			if got := trust.Match(b, c); got != tt.want {
				t.Errorf("Match = %v, want %v for %+v and %+v", got, tt.want, b, c)
			}
		})
	}
}

func TestForgeOfNamesTheForgeAndItsHost(t *testing.T) {
	tests := []struct{ issuer, forge, host string }{
		{config.GitHubIssuer, "github", "github.com"},
		// GitHub's issuer of an enterprise is the same host with the enterprise's name for its path.
		{config.GitHubIssuer + "/acme", "github", "github.com"},
		{"https://token.actions.githubusercontent.com.example.com", "github", "token.actions.githubusercontent.com.example.com"},
		{"https://token.actions.githubusercontent.com:8443/acme", "github", "token.actions.githubusercontent.com:8443"},
		{"http://127.0.0.1:5556", "github", "127.0.0.1:5556"},
		{"https://ci.example.com/oidc", "github", "ci.example.com"},
	}
	for _, tt := range tests {
		forge, host := trust.ForgeOf(tt.issuer)

		if forge != tt.forge || host != tt.host {
			t.Errorf("ForgeOf(%q) = %q, %q, want %q, %q", tt.issuer, forge, host, tt.forge, tt.host)
		}
	}
}

func TestTheEventsAreTheFourAndNeverPullRequestTarget(t *testing.T) {
	want := []string{"push", "pull_request", "workflow_dispatch", "schedule"}

	if !slices.Equal(trust.Events, want) || trust.MaxBindings != 8 {
		t.Errorf("the events are %v and the most is %d, want %v and 8", trust.Events, trust.MaxBindings, want)
	}
}

// A binding's repository and the repository of the address a finding's page links to are held to one rule, which is this.
func TestValidRepositoryIsOwnerAndNameAndNeitherIsADotSegment(t *testing.T) {
	long := strings.Repeat("p", 100)
	for _, c := range []struct {
		name       string
		repository string
		want       bool
	}{
		{"owner and name", "example/project", true},
		{"dots, hyphens and underscores inside a name", "my-org/some.repo_v2", true},
		{"a name of a dot and a letter", "example/.a", true},
		{"a hundred characters each", long + "/" + long, true},
		{"over a hundred characters", "example/" + long + "p", false},
		{"no owner", "project", false},
		{"three parts", "example/project/more", false},
		{"an owner of one dot", "./project", false},
		{"an owner of two dots", "../project", false},
		{"a name of one dot", "example/.", false},
		{"a name of two dots", "example/..", false},
		{"a space", "exam ple/project", false},
		{"an address", "https://github.com/example/project", false},
		{"a query", "example/project?x=1", false},
		{"a newline at the end", "example/project\n", false},
		{"empty", "", false},
	} {
		if got := trust.ValidRepository(c.repository); got != c.want {
			t.Errorf("%s: ValidRepository(%q) = %v, want %v", c.name, c.repository, got, c.want)
		}
	}
}
