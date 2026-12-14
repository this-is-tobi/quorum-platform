package tokens

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

// Gate is what runs before a route that takes a form reads it, for the token service and for the start of a device
// sign-in alike, so that neither is the cheaper way to ask: it says the answer is never cached, lets a source through only
// within its limit, and reads the form under its cap, so that a body over the cap is the route's own refusal and not Huma's
// 413. A request is counted before its form is read, so that a source over its limit costs no body, but for the few at once
// that a route that names an Uncounted may read first, since what the form is decides whether the request is counted.
type Gate struct {
	// Limiter is the allowance of a source, the one the whole platform's token routes share.
	Limiter *api.SourceLimiter
	// Timeout is how long the form may take to arrive, and Limit the most it may hold, in bytes.
	Timeout time.Duration
	Limit   int64
	// Malformed is the route's answer for a body that is no form, or is over the limit.
	Malformed func() *problem.Problem
	// Refused, when it is set, is told of a form the gate refused, so that the route writes its line of the log.
	Refused func(ctx context.Context, refusal *problem.Problem)
	// Uncounted, when it is set, says of a form that was read whether the request is one the limit leaves alone: it is
	// then let through in no bucket's name, the source's or the server's. A form the gate refused is always counted, and so
	// is any the route does not vouch for, so a route that cannot tell, or that fails to, loses nothing of the limit.
	Uncounted func(ctx context.Context, form []byte) bool
	// Places bounds how many requests at once may be read before they are counted, which is what Uncounted needs and what
	// costs a read of the form and whatever Uncounted asks, for a source that may have nothing left. A request takes a place
	// without waiting, and gives it back once it is decided: when none is free, or the gate has none, the request is counted
	// first, as every request is of a route that names no Uncounted.
	Places Places
}

// Places is a number of places that are taken without waiting.
type Places chan struct{}

// NewPlaces is n places, all free.
func NewPlaces(n int) Places { return make(Places, n) }

// take says whether a place was free, and takes it. No place at all, a nil Places, is never free.
func (p Places) take() bool {
	select {
	case p <- struct{}{}:
		return true
	default:
		return false
	}
}

// give returns a place that take gave.
func (p Places) give() { <-p }

// Middleware is the gate as Huma runs it before the operation.
func (g Gate) Middleware(ctx huma.Context, next func(huma.Context)) {
	r, w := humago.Unwrap(ctx)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	early := g.Uncounted != nil && g.Places.take()
	if !early && !g.allow(r, w) {
		return
	}
	var (
		body    []byte
		refusal *problem.Problem
	)
	if early {
		var uncounted bool
		if body, refusal, uncounted = g.readFirst(ctx, r, w); !uncounted && !g.allow(r, w) {
			return
		}
	} else {
		body, refusal = g.readForm(ctx, r, w)
	}
	if refusal != nil {
		if g.Refused != nil {
			g.Refused(r.Context(), refusal)
		}
		problem.Write(w, refusal)
		return
	}
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	next(ctx)
}

// allow counts the request in its source's bucket and the server's, and answers 429 request.throttled, with the seconds to
// wait, when either is empty. It says whether the request may go on.
func (g Gate) allow(r *http.Request, w http.ResponseWriter) bool {
	ok, wait := g.Limiter.Allow(r)
	if !ok {
		problem.Write(w, api.Throttled(wait).WithHeader("Retry-After", strconv.Itoa(int(wait/time.Second))))
	}
	return ok
}

// readFirst is readForm for a request that holds a place, and whether the limit leaves the request alone. The place is given
// back as soon as that is known, whatever happens, so that no request holds one while it waits for its turn to be counted.
func (g Gate) readFirst(ctx huma.Context, r *http.Request, w http.ResponseWriter) (body []byte, refusal *problem.Problem, uncounted bool) {
	defer g.Places.give()
	body, refusal = g.readForm(ctx, r, w)
	return body, refusal, refusal == nil && g.Uncounted(r.Context(), body)
}

// readForm is the request's body, once it is known to be a form that is not over the cap. A body that is over it, or
// that cannot be read, is the route's own 400. One that did not arrive in time is 408 request.timeout and one whose
// client went away is 499 request.abandoned, as on every route that reads its body. A deadline that cannot be set is a
// limit that cannot be held, so the request is refused as a failure of the platform's and not read without it.
func (g Gate) readForm(ctx huma.Context, r *http.Request, w http.ResponseWriter) ([]byte, *problem.Problem) {
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != formType {
		return nil, g.Malformed()
	}
	if err := ctx.SetReadDeadline(time.Now().Add(g.Timeout)); err != nil {
		return nil, obs.InternalError(r.Context(), fmt.Errorf("the form's read deadline cannot be set: %w", err))
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, g.Limit))
	switch {
	case err == nil:
		return body, nil
	case errors.Is(err, os.ErrDeadlineExceeded):
		return nil, api.RequestTimeout(g.Timeout)
	case r.Context().Err() != nil:
		return nil, obs.Failure(r.Context(), r.Context().Err())
	}
	return nil, g.Malformed()
}

// readFirstPlaces is how many requests of the token service may be read before they are counted at once. The form is read
// first so that the poll of a terminal that keeps its interval is left out of the count, and each of those costs a form read of
// up to 16 KiB, held for up to 10 seconds, and a lookup in the database, for a source that may have nothing left. A request
// that finds all four places taken is counted before its form is read, as every request of any other route is.
const readFirstPlaces = 4

// gate is the token service's gate: the form of at most 16 KiB, a refusal of it written to the log as an exchange's, and the
// poll of a terminal that keeps its interval left out of the count, for as many at once as there are places.
func (s *service) gate() Gate {
	return Gate{
		Limiter: s.Limiter, Timeout: s.FormTimeout, Limit: maxForm, Malformed: invalidRequest,
		Refused:   func(ctx context.Context, refusal *problem.Problem) { s.record(ctx, &attempt{}, refusal) },
		Uncounted: s.pollsAStoredSignIn, Places: NewPlaces(readFirstPlaces),
	}
}
