package tokens

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// grantDevice is the device grant of RFC 8628 section 3.4.
	grantDevice = "urn:ietf:params:oauth:grant-type:device_code"

	// DeviceClientID is the one client the device grant takes: the platform's own runner.
	DeviceClientID = "quorum-runner"

	// slowDownStep is the seconds a terminal that asked too soon is told to wait more, as RFC 8628 section 3.5 gives it.
	slowDownStep = 5

	// deviceCodeBytes is the entropy of a device code: 32 random bytes, which no one guesses and no table of hashes holds.
	deviceCodeBytes = 32
)

// MintDeviceCode makes a device code and the hash the database keeps of it: 32 random bytes, written as the 43 characters of
// base64url, and its SHA-256, as a submit token is kept. The start of a sign-in gives the code to the terminal and keeps the hash.
func MintDeviceCode() (raw string, hash []byte, err error) {
	secret := make([]byte, deviceCodeBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", nil, fmt.Errorf("drawing a device code: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(secret)
	return raw, HashDeviceCode(raw), nil
}

// HashDeviceCode is the hash the database keeps of a device code: its SHA-256.
func HashDeviceCode(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// deviceCodeShaped says whether a text is the shape of a device code the platform makes. One that is not is no code of
// any sign-in, and is refused before the database is asked.
func deviceCodeShaped(code string) bool {
	secret, err := base64.RawURLEncoding.Strict().DecodeString(code)
	return err == nil && len(secret) == deviceCodeBytes
}

// pollsAStoredSignIn says whether a form is the poll of a device code that the limit leaves alone: a terminal that waits for
// a person to allow its sign-in and asks at the pace it was given. Behind a gateway every terminal has the one source
// address, and a poll every five seconds from each would spend the allowance of the whole organization, so the polls of a
// client that keeps its interval are not counted. That is all that is: a poll of a sign-in that is pending or allowed, that has
// not ended, and that comes at or after the time its interval ended, which is the test keepWaiting applies, and only while the
// limiter's allowance of such polls has one left: that allowance is the server's, 1,200 a minute, so that the polls the limit
// leaves alone are bounded in total and not only one sign-in by one. A poll that comes sooner, or past the allowance, is
// counted, and is told to slow down as before, or refused when its source has nothing left; a sign-in that was used, denied
// or ended, a code no sign-in holds, a code that is not of the platform's shape, another client, a form that repeats a
// parameter and a lookup that fails for any reason are counted like any request, so that a client that ignores its interval,
// or a flood of made-up codes, meets the limit and nothing fails open.
func (s *service) pollsAStoredSignIn(ctx context.Context, body []byte) bool {
	f, ok := parseForm(body)
	if !ok || f.grantType != grantDevice || f.clientID != DeviceClientID || !deviceCodeShaped(f.deviceCode) {
		return false
	}
	now := store.Timestamp(s.Clock())
	var row db.DeviceLoginByHashRow
	err := s.Store.WithOrgRead(ctx, func(q *db.Queries) error {
		var err error
		row, err = q.DeviceLoginByHash(ctx, HashDeviceCode(f.deviceCode))
		return err
	})
	waiting := row.State == "pending" || row.State == "allowed"
	// The allowance is asked last, so that only a poll that is fit to be left alone spends any of it.
	return err == nil && waiting && now.Before(row.ExpiresAt) && !polledTooSoon(row, now) && s.Limiter.Exempt()
}

// polledTooSoon says whether a poll at a time comes before the interval of the sign-in, counted from its last poll, ended. The
// first poll is never too soon.
func polledTooSoon(row db.DeviceLoginByHashRow, now time.Time) bool {
	return row.LastPollAt != nil && now.Before(row.LastPollAt.Add(time.Duration(row.IntervalS)*time.Second))
}

// devicePoll is what a poll of a device code came to: the token it was given, or the refusal it is answered with.
type devicePoll struct {
	answer  Answer
	refusal error
}

// pollDevice answers a terminal that asks for the token of a device code, which it was given when the sign-in began. The
// sign-in is read by the hash of the code, and what it says decides: spent, denied and ended answer at once, an allowed one
// gives its token, once, and one that waits is told so, or told to slow down when it asked before its interval ended.
//
// A refusal that has written something, which a poll that waits has (when it asked, and a longer interval for one that asked
// too soon), is returned after the transaction commits, since a transaction that returns an error is rolled back.
func (s *service) pollDevice(ctx context.Context, f form) (Answer, error) {
	if f.deviceCode == "" || f.clientID != DeviceClientID {
		return Answer{}, invalidDeviceRequest()
	}
	if !deviceCodeShaped(f.deviceCode) {
		return Answer{}, invalidGrant()
	}
	now := store.Timestamp(s.Clock())
	var poll devicePoll
	err := s.Store.WithOrg(ctx, func(q *db.Queries) error {
		row, err := q.DeviceLoginByHash(ctx, HashDeviceCode(f.deviceCode))
		switch {
		case errors.Is(err, store.ErrNoRows):
			poll.refusal = invalidGrant()
			return nil
		case err != nil:
			return err
		}
		switch {
		case row.State == "used":
			poll.refusal = invalidGrant()
		case row.State == "denied":
			poll.refusal = accessDenied()
		case !now.Before(row.ExpiresAt):
			poll.refusal = expiredCode()
		case row.State == "allowed":
			return takeDeviceToken(ctx, q, row.ID, now, &poll)
		default:
			return keepWaiting(ctx, q, row, now, &poll)
		}
		return nil
	})
	switch {
	case err != nil:
		return Answer{}, err
	case poll.refusal != nil:
		return Answer{}, poll.refusal
	}
	return poll.answer, nil
}

// takeDeviceToken spends the allowed sign-in and gives the person who allowed it a token for the project. The sign-in moves
// from allowed to used in the one statement that returns the person, so that two polls that read it allowed together are
// told apart there: the one that finds no row gets the refusal and mints nothing.
//
// The token's ten minutes begin at the allow and not at the poll, so that the end the person was told when they allowed it,
// which is the allow and ten minutes, is the end of the token, whenever the terminal comes for it. It always has life left: the
// poll comes before the sign-in's end, which is no later than ten minutes after the allow, and expires_in is what is left.
func takeDeviceToken(ctx context.Context, q *db.Queries, id uuid.UUID, now time.Time, poll *devicePoll) error {
	used, err := q.UseDeviceLogin(ctx, db.UseDeviceLoginParams{ID: id, Now: now})
	switch {
	case errors.Is(err, store.ErrNoRows):
		poll.refusal = invalidGrant()
		return nil
	case err != nil:
		return err
	case used.PersonID == nil:
		return errors.New("an allowed sign-in names no person")
	}
	raw, hash, err := Mint()
	if err != nil {
		return err
	}
	end := used.DecidedAt.Add(Lifetime)
	if _, err := q.InsertSubmitToken(ctx, db.InsertSubmitTokenParams{
		ProjectID: used.ProjectID, TokenHash: hash, PersonID: used.PersonID, ExpiresAt: end,
	}); err != nil {
		return err
	}
	poll.answer = Answer{AccessToken: raw, IssuedTokenType: tokenTypeAccess, TokenType: "Bearer", ExpiresIn: int(end.Sub(now) / time.Second)}
	return nil
}

// keepWaiting notes the poll of a sign-in that waits and answers it: a poll before the interval ended is told to slow down,
// and the interval is five seconds longer from then on, as RFC 8628 section 3.5 asks of a server; any other is told that the
// person has not allowed it yet. The first poll is never too soon, and an allowed code is answered at once, however soon.
func keepWaiting(ctx context.Context, q *db.Queries, row db.DeviceLoginByHashRow, now time.Time, poll *devicePoll) error {
	interval := row.IntervalS
	poll.refusal = authorizationPending()
	if polledTooSoon(row, now) {
		interval += slowDownStep
		poll.refusal = slowDown()
	}
	return q.TouchDeviceLogin(ctx, db.TouchDeviceLoginParams{ID: row.ID, PolledAt: now, IntervalS: interval})
}
