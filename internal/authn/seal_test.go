package authn_test

import (
	"bytes"
	"net/http"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

func TestTokensAreSealedToTheirSession(t *testing.T) {
	key := platformtest.NewKey(t)
	sessionA, sessionB := []byte("the id hash of session A"), []byte("the id hash of session B")
	plaintext := []byte(`{"refresh_token":"a refresh token"}`)

	sealed, err := authn.Seal(key, plaintext, sessionA)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("a refresh token")) {
		t.Fatal("the sealed tokens hold the plaintext")
	}
	if opened, err := authn.Open(key, sealed, sessionA); err != nil || !bytes.Equal(opened, plaintext) {
		t.Fatalf("the tokens do not open under their own session: %q, %v", opened, err)
	}
	if again, _ := authn.Seal(key, plaintext, sessionA); bytes.Equal(again, sealed) {
		t.Error("sealing the same tokens twice gives the same bytes: the nonce is not fresh")
	}
	if _, err := authn.Open(key, sealed, sessionB); err == nil {
		t.Error("the tokens of session A open as session B's")
	}
	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 1
	if _, err := authn.Open(key, tampered, sessionA); err == nil {
		t.Error("tokens changed after sealing still open")
	}
	if _, err := authn.Seal(key[:16], plaintext, sessionA); err == nil {
		t.Error("a key of 16 bytes seals: the key is 32 bytes, AES-256")
	}

	// In the database: the tokens of one row moved to another do not open there, and
	// the session they were moved to ends at its next refresh.
	p := newPlatform(t, setup{accessTTL: time.Minute})
	alice, mallory := p.browser(), p.browser()
	alice.signedIn(ada.Subject)
	mallory.signedIn(grace.Subject)
	p.asOwner(func(exec func(string, ...any)) {
		exec("update sessions set tokens = (select tokens from sessions where id_hash = $2) where id_hash = $1",
			idHash(t, mallory.cookies[authn.CookieName]), idHash(t, alice.cookies[authn.CookieName]))
	})
	p.clock.Advance(2 * time.Minute)

	if a := mallory.me(); !ended(a) {
		t.Errorf("the session given another's tokens answered %d %q at its refresh, want it ended", a.status, a.body)
	}
	if a := alice.me(); a.status != http.StatusOK {
		t.Errorf("the session whose tokens were copied answered %d %q, want it alive", a.status, a.body)
	}
}

func TestANewSessionKeyEndsTheSessionsSealedUnderTheOld(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	b.signedIn(ada.Subject)

	p.useKey(platformtest.NewKey(t))

	if a := b.me(); !ended(a) {
		t.Errorf("a session sealed under the old key answered %d %q, want it ended", a.status, a.body)
	}
	if _, found := p.session(b); found {
		t.Error("the session sealed under the old key is still there")
	}
	again := p.browser()
	again.signedIn(ada.Subject)
	if a := again.me(); a.status != http.StatusOK {
		t.Errorf("a sign-in under the new key answered %d %q, want 200", a.status, a.body)
	}
}
