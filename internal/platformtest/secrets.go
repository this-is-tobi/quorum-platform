package platformtest

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
)

const (
	// ClientID and ClientSecret are the client the test provider knows and the platform
	// signs in as.
	ClientID     = "quorum-platform"
	ClientSecret = "the-client-secret-of-the-tests"
)

// NewKey is 32 random bytes, a session key.
func NewKey(t testing.TB) []byte {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return key
}

// LoadSecrets reads the client secret and the session key as serve does, from files that
// end in a line break, as echo and kubectl create secret write them.
func LoadSecrets(t testing.TB, secret string, key []byte) *authn.Secrets {
	t.Helper()
	files := map[string][]byte{
		"/run/secrets/client-secret": []byte(fmt.Sprintln(secret)),
		"/run/secrets/session-key":   []byte(fmt.Sprintln(base64.StdEncoding.EncodeToString(key))),
	}
	cfg := config.Config{OIDC: &config.OIDC{
		Issuer: ExampleIssuer, ClientID: ClientID,
		ClientSecretFile: "/run/secrets/client-secret", SessionKeyFile: "/run/secrets/session-key",
	}}
	secrets, problems := authn.Load(cfg, func(path string) ([]byte, error) {
		if content, found := files[path]; found {
			return content, nil
		}
		return nil, os.ErrNotExist
	})
	if len(problems) != 0 {
		t.Fatalf("loading the secrets: %v", problems)
	}
	return secrets
}
