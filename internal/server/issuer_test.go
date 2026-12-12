package server

import (
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
)

// The issuer of the people who can sign in is computed once by the server and handed to what reads it: the
// choices' first admin line counts the admins among them, and admin holds no copy of the rule.
func TestTheSignInIssuerIsComputedOnce(t *testing.T) {
	oidc, local := config.Config{OIDC: &config.OIDC{Issuer: "https://sso.example.com/realms/example"}}, config.Config{}

	if got, want := signInIssuer(oidc), oidc.OIDC.Issuer; got != want {
		t.Errorf("the OIDC mode's issuer is %q, want %q", got, want)
	}
	if got := signInIssuer(local); got != authn.LocalIssuer {
		t.Errorf("the local mode's issuer is %q, want %q", got, authn.LocalIssuer)
	}
	source := choicesSource(oidc, Deps{}, "given.example.com")
	if source.SignInIssuer != "given.example.com" {
		t.Errorf("the choices read the issuer %q, want the one they were given", source.SignInIssuer)
	}
	if source.UploadsAtOnce != ingest.Concurrent {
		t.Errorf("the choices read %d uploads at once, want ingest's %d", source.UploadsAtOnce, ingest.Concurrent)
	}
	if source.SubmitTokenLifetime != 10*time.Minute {
		t.Errorf("the choices read a submit token's lifetime of %s, want 10 minutes", source.SubmitTokenLifetime)
	}
}
