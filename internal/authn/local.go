package authn

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// LocalIssuer and LocalSubject are the one principal of the local mode, whom the
	// server's wiring gives the admin role at every local sign-in, whatever admins the
	// organization has (PF51, members.GrantLocalAdmin): no one else can sign in there.
	LocalIssuer  = "local"
	LocalSubject = "admin"
	// localAdminName is what the local admin is called, on the members page and in GET /v1/me.
	localAdminName = "Local admin"

	// codeSymbols is Crockford's base32: no I, L, O or U, so that a code read off a
	// console is not mistaken. A code is codeLength of them, 60 bits, each drawn from the
	// system's randomness; 256 is a multiple of 32, so a byte's low five bits are uniform.
	codeSymbols = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	codeLength  = 12
	// codeLifetime is how long a code may be used, maxCodeTries how many wrong tries
	// kill the codes still live, and newCodeEvery how often another is printed.
	codeLifetime = 10 * time.Minute
	maxCodeTries = 5
	newCodeEvery = time.Minute
	// maxCodeBody bounds the sign-in's body: a code is a few characters.
	maxCodeBody = 1 << 10
)

var (
	// ErrTooSoon is a code asked for less than a minute after the last was printed.
	ErrTooSoon = errors.New("a code was printed less than a minute ago")
	// ErrCodeInvalid is a code that signs no one in: wrong, used, expired or dead of its tries.
	ErrCodeInvalid = errors.New("the code is not valid: it may be used, expired or mistyped")

	errOffLoopback = errors.New("the local sign-in's cookie is set on a loopback origin alone, and the public URL is none")
)

func codeInvalid() *problem.Problem {
	return problem.New(http.StatusUnauthorized, "auth.code-invalid", "That code is not valid: it may be used, expired or mistyped.")
}

func codeTooSoon() *problem.Problem {
	return problem.New(http.StatusTooManyRequests, "auth.code-too-soon", "A new code was printed less than a minute ago.")
}

// Local is the single-machine sign-in: with no identity provider, a code printed on
// the console, which whoever holds the console enters on the sign-in page, signs the one
// local admin in. The platform answers on the loopback alone in this mode, which the
// configuration holds, so the console is the one place the code is shown: never the log,
// where a line is kept and shipped, and never a response. The database holds its hash.
type Local struct {
	console   io.Writer
	publicURL *url.URL
	sessions  *Sessions

	mu sync.Mutex
	// printed is when the last code was printed, zero before the first: the minute between
	// two is counted by this process, since two never share a console.
	printed time.Time
}

// NewLocal is the local sign-in of the organization store holds, printing on console the
// addresses of publicURL. Its Sessions are the ones a server serves with: the caller sets
// their Idle and Max, and a Clock where time is not the system's.
func NewLocal(s *store.Store, console io.Writer, publicURL *url.URL) *Local {
	l := &Local{console: console, publicURL: publicURL}
	l.sessions = &Sessions{Store: s, local: l}
	return l
}

// Sessions are the sessions the local sign-in begins, of the local mode: their cookie is
// qp-session, and nothing of the OIDC mode's is a session in them.
func (l *Local) Sessions() *Sessions { return l.sessions }

// PrintCode makes a code and prints it on the console, as one line, with the address of the
// sign-in page: `sign in at <public URL>/sign-in/local with the code ABCD-EFGH-JKMN (valid
// 10 minutes, once)`. The database keeps its hash alone. A code printed less than a minute
// after the last is ErrTooSoon, and nothing is made. The codes already printed stay good
// until they are used, end, or die of their tries.
func (l *Local) PrintCode(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.sessions.now()
	if !l.printed.IsZero() && now.Sub(l.printed) < newCodeEvery {
		return ErrTooSoon
	}
	code := newCode()
	err := l.sessions.Store.WithOrg(ctx, func(q *db.Queries) error {
		return q.CreateLocalCode(ctx, db.CreateLocalCodeParams{
			CodeHash: hashOf([]byte(code)), CreatedAt: now, ExpiresAt: now.Add(codeLifetime),
		})
	})
	if err != nil {
		return err
	}
	line := fmt.Sprintf("sign in at %s/sign-in/local with the code %s (valid 10 minutes, once)\n", l.publicURL, grouped(code))
	if _, err := io.WriteString(l.console, line); err != nil {
		return err
	}
	l.printed = now
	return nil
}

// newCode is codeLength symbols of Crockford's base32 from the system's randomness.
func newCode() string {
	code := randomBytes(codeLength)
	for i, b := range code {
		code[i] = codeSymbols[b&31]
	}
	return string(code)
}

// grouped writes a code in groups of four, as the console shows it.
func grouped(code string) string {
	return code[:4] + "-" + code[4:8] + "-" + code[8:]
}

// normalizeCode is the code a person typed, as it is kept: upper case, with no dash or
// white space, and Crockford's forgiveness (O is read as 0, I and L as 1). It is false for
// anything that is not codeLength symbols after that. Only ASCII letters are folded, so a
// character that merely looks like one is no symbol.
func normalizeCode(typed string) (string, bool) {
	var code strings.Builder
	for _, r := range typed {
		switch {
		case r == '-' || r == ' ' || r == '\t' || r == '\n' || r == '\r':
			continue
		case r >= 'a' && r <= 'z':
			r -= 'a' - 'A'
		}
		switch r {
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		if r >= 0x80 || !strings.ContainsRune(codeSymbols, r) || code.Len() == codeLength {
			return "", false
		}
		code.WriteRune(r)
	}
	if code.Len() != codeLength {
		return "", false
	}
	return code.String(), true
}

// SignIn signs the local admin in when code is one that is live, using it: of any number of
// sign-ins with the same code, one succeeds. A code that matches none is a wrong try, counted
// against every code still live, so that five of them end every one; a malformed code is one.
// The code is compared with each live code's hash without stopping at the first, and no
// answer says which of the ways it failed. On success the session begins and its cookie is
// set; the session the request r came with, when it holds, ends: whoever typed the code
// confirmed that it is them. It is ErrCodeInvalid when no one is signed in by the code, and a failure to
// reach the database as it is.
//
// The cookie of this mode has no __Host- prefix and no Secure, so it is set on a loopback
// origin alone: a public URL that is none is refused, and the code is not spent.
func (l *Local) SignIn(ctx context.Context, w http.ResponseWriter, r *http.Request, code string) error {
	if !config.IsLocalName(l.publicURL.Hostname()) {
		return errOffLoopback
	}
	confirmed, _, err := l.sessions.held(ctx, r)
	var none *problem.Problem
	if err != nil && !errors.As(err, &none) {
		return err
	}
	now := l.sessions.now()
	given, shaped := normalizeCode(code)
	want := hashOf([]byte(given))
	matched := false
	err = l.sessions.Store.WithOrg(ctx, func(q *db.Queries) error {
		live, err := q.LiveLocalCodes(ctx, db.LiveLocalCodesParams{Now: now, MaxTries: maxCodeTries})
		if err != nil {
			return err
		}
		found := 0
		for _, hash := range live {
			found |= subtle.ConstantTimeCompare(want, hash)
		}
		if matched = shaped && found == 1; matched {
			used, err := q.UseLocalCode(ctx, db.UseLocalCodeParams{Now: &now, CodeHash: want, MaxTries: maxCodeTries})
			if err != nil {
				return err
			}
			matched = used == 1
		}
		if !matched {
			_, err = q.CountWrongLocalTry(ctx, db.CountWrongLocalTryParams{Now: now, MaxTries: maxCodeTries})
		}
		return err
	})
	switch {
	case err != nil:
		return err
	case !matched:
		return ErrCodeInvalid
	}
	admin := Principal{Issuer: LocalIssuer, Subject: LocalSubject, Name: localAdminName, AuthAt: now}
	return l.sessions.Begin(ctx, w, admin, Arrival{Mode: modeLocal, Replaces: confirmed})
}

type localSignInInput struct {
	Body struct {
		Code string `json:"code" minLength:"1" maxLength:"64" doc:"The code the console shows, twelve characters of Crockford's base32 in groups of four. Case, dashes and spaces do not matter."`
	}
}

// registerLocal adds the local mode's two routes, public, which answer 404 in the OIDC mode:
// POST /auth/local, which signs the local admin in with a code, and POST /auth/local/code,
// which prints another when the sign-in page asks, at most once a minute. The 404 is given
// before the request is read, so that a body that is no code is no more answered than one that is.
func registerLocal(a huma.API, reg *routes.Registry, s *Sessions) {
	onlyInTheLocalMode := huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
		if !s.signsInLocally() {
			_, w := humago.Unwrap(ctx)
			problem.Write(w, routes.NotFound())
			return
		}
		next(ctx)
	}}

	api.Register(a, reg, huma.Operation{
		OperationID: "sign-in-local",
		Method:      http.MethodPost,
		Path:        "/auth/local",
		Summary:     "Sign the local admin in with the one-time code the console shows",
		Description: "The single-machine mode alone: with an identity provider, 404. A code is used once, valid for 10 minutes, " +
			"and five wrong tries end every code still live.",
		Tags:            []string{"sign-in"},
		DefaultStatus:   http.StatusNoContent,
		MaxBodyBytes:    maxCodeBody,
		BodyReadTimeout: 5 * time.Second,
		Middlewares:     onlyInTheLocalMode,
	}, routes.Public, func(ctx context.Context, in *localSignInInput) (*struct{}, error) {
		req, ok := ctx.Value(requestKey{}).(*request)
		if !ok || !s.signsInLocally() {
			return nil, routes.NotFound()
		}
		switch err := s.local.SignIn(ctx, req.w, req.r, in.Body.Code); {
		case errors.Is(err, ErrCodeInvalid):
			return nil, codeInvalid()
		case err != nil:
			return nil, err
		}
		return &struct{}{}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID:   "print-local-code",
		Method:        http.MethodPost,
		Path:          "/auth/local/code",
		Summary:       "Print a new one-time code on the console",
		Description:   "The single-machine mode alone: with an identity provider, 404. At most one a minute.",
		Tags:          []string{"sign-in"},
		DefaultStatus: http.StatusNoContent,
		Middlewares:   onlyInTheLocalMode,
	}, routes.Public, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if !s.signsInLocally() {
			return nil, routes.NotFound()
		}
		switch err := s.local.PrintCode(ctx); {
		case errors.Is(err, ErrTooSoon):
			return nil, huma.ErrorWithHeaders(codeTooSoon(), http.Header{"Retry-After": {"60"}})
		case err != nil:
			return nil, err
		}
		return &struct{}{}, nil
	})
}
