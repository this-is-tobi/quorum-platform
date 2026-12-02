package authn

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/oauth2"

	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// awayFor is how long a provider that did not answer a refresh is not asked again:
	// the requests meanwhile fail at once, rather than each waiting for it in turn.
	awayFor = 5 * time.Second
	// refreshTimeout bounds a refresh: the wait for another server's lock on the row,
	// then the provider's answer.
	refreshTimeout = 2*callTimeout + 5*time.Second
)

// errGone is a session the provider or the platform's key no longer stands behind.
var errGone = errors.New("the session can no longer be refreshed")

// providerAway is a refresh the provider did not answer, which ends no session.
type providerAway struct{ cause error }

func (e providerAway) Error() string {
	return "the identity provider did not refresh a session: " + describe(e.cause)
}

// down says whether the provider's own call failed, by its transport or with a 5xx
// answer, which is what makes it away for every session. Another refusal, or a
// precondition of the platform's such as an issuer not yet discovered, concerns the
// one session.
func (e providerAway) down() bool {
	var refused *oauth2.RetrieveError
	if errors.As(e.cause, &refused) {
		return refused.Response != nil && refused.Response.StatusCode >= http.StatusInternalServerError
	}
	var transport *url.Error
	return errors.As(e.cause, &transport)
}

// refresh asks the provider for new tokens, once for every request of the session
// that finds the access token expired. On this server those requests share one
// refresh, and wait for it holding no database connection; across servers the
// session's row is locked, so that the second server finds the token the first
// refreshed. The provider's refusal (invalid_grant: the person disabled, signed out,
// or the refresh token's family revoked) ends the session, as do tokens that no
// longer open and tokens that hold no refresh token. A provider that is down, its
// transport failing or its answer a 5xx, is not asked again for a few seconds, and
// the requests meanwhile fail at once.
func (s *Sessions) refresh(ctx context.Context, id []byte, p Principal) error {
	if s.providerIsAway() {
		return unavailable()
	}
	_, err, _ := s.refreshing.Do(string(id), func() (any, error) {
		// The refresh is every waiting request's, so the one that began it leaving
		// does not end it for the others.
		shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
		defer cancel()
		err := s.refreshLocked(shared, id, p)
		var away providerAway
		switch {
		case errors.Is(err, errGone):
			obs.Log(ctx).Info("a session ended at its refresh")
		case errors.As(err, &away):
			if away.down() {
				s.markProviderAway()
			}
			obs.Log(ctx).Warn("the identity provider did not refresh a session", "cause", describe(away.cause))
		}
		return nil, err
	})
	var away providerAway
	switch {
	case errors.Is(err, errGone):
		return s.end(ctx, id)
	case errors.As(err, &away):
		return unavailable()
	}
	return err
}

func (s *Sessions) providerIsAway() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now().Before(s.awayUntil)
}

func (s *Sessions) markProviderAway() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.awayUntil = s.now().Add(awayFor)
}

// refreshLocked is one refresh, the session's row locked for update until it ends:
// the row is read again under the lock, and a token another server refreshed
// meanwhile is kept as it is.
func (s *Sessions) refreshLocked(ctx context.Context, id []byte, p Principal) error {
	return s.Store.WithOrg(ctx, func(q *db.Queries) error {
		locked, err := q.LockSessionTokens(ctx, id)
		if errors.Is(err, store.ErrNoRows) {
			return errGone
		}
		if err != nil {
			return err
		}
		now := s.now()
		if locked.AccessExpiresAt != nil && now.Before(*locked.AccessExpiresAt) {
			return nil
		}
		kept, err := s.open(id, locked.Tokens, locked.KeyID)
		if err != nil || kept.Refresh == "" {
			// A provider that issued no refresh token cannot be asked whether the person
			// may stay: the session ends with its access token, so that a person disabled
			// there is out within the token's life.
			return errGone
		}
		fresh, err := s.OIDC.refresh(ctx, kept.Refresh)
		var refused *oauth2.RetrieveError
		switch {
		case errors.As(err, &refused) && refused.ErrorCode == "invalid_grant":
			return errGone
		case err != nil:
			return providerAway{cause: err}
		}
		next := tokens{Access: fresh.AccessToken, Refresh: fresh.RefreshToken, ID: kept.ID}
		if raw, _ := fresh.Extra("id_token").(string); raw != "" {
			d := s.OIDC.current()
			idToken, err := s.OIDC.verify(ctx, d, raw)
			if err != nil || idToken.Subject != p.Subject {
				return errGone
			}
			next.ID = raw
		}
		sealed, err := s.seal(id, next)
		if err != nil {
			return err
		}
		keyID, accessExpires := s.keyID(), now.Add(accessTTL(fresh))
		return q.UpdateSessionTokens(ctx, db.UpdateSessionTokensParams{IDHash: id, Tokens: sealed, KeyID: &keyID, AccessExpiresAt: &accessExpires})
	})
}
