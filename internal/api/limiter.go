package api

import (
	"fmt"
	"math"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

// tokens is a bucket's content as of a time: refilled by the time that has passed, up to its burst, when it is read.
type tokens struct {
	count float64
	at    time.Time
}

func (b tokens) refilled(now time.Time, perSecond, burst float64) float64 {
	if elapsed := now.Sub(b.at); elapsed > 0 {
		return math.Min(burst, b.count+elapsed.Seconds()*perSecond)
	}
	return b.count
}

// What the limit leaves alone, for the platform as a whole: the poll of a terminal that waits for a person is not counted,
// and the polls of all of them together are held to 1,200 a minute, which is 100 terminals at their interval of 5 seconds,
// with 100 at once. Each pod holds its own.
const (
	exemptPerSecond = 20
	exemptBurst     = 100
)

// SourceLimiter allows a number of requests a minute to each source address, with a burst, under a number a minute to the
// server as a whole: what bounds a route anyone may call and that spends the platform's time, such as the exchange of a
// CI's token and the device sign-in. A source is the host of the request's RemoteAddr and nothing a client writes: no
// forwarded header is read, since one needs a list of proxies to trust, and an address a client names would be a bucket
// of its own for the asking. Behind a gateway every request has the gateway's address, so there the bucket of the source is
// the one that binds, and it holds the whole organization's requests together.
//
// The limiter keeps at most maxSources buckets. When it holds that many and a new source comes, it drops a bucket that has
// refilled to its burst, which holds nothing a new one would not; only when every one is still spending is the new source
// refused, until the first of them refills. A limiter that refused a new source for good once full would be shut by
// whoever sent from enough addresses, and an IPv6 client has as many as it likes.
type SourceLimiter struct {
	mu         sync.Mutex
	clock      func() time.Time
	rate       float64
	burst      float64
	serverRate float64
	serverMax  float64
	server     tokens
	sources    map[string]*tokens
	maxSources int
	exempt     *Bucket
}

// NewSourceLimiter allows each source perMinute requests a minute and burst at once, the server totalPerMinute and as many at
// once, and remembers maxSources sources at most. Every bucket starts full, and the clock measures the refill.
func NewSourceLimiter(perMinute, burst, totalPerMinute, maxSources int, clock func() time.Time) *SourceLimiter {
	return &SourceLimiter{
		clock: clock, rate: float64(perMinute) / 60, burst: float64(burst),
		serverRate: float64(totalPerMinute) / 60, serverMax: float64(totalPerMinute),
		server:  tokens{count: float64(totalPerMinute), at: clock()},
		sources: map[string]*tokens{}, maxSources: maxSources,
		exempt: NewBucket(exemptPerSecond, exemptBurst, clock),
	}
}

// WithExemptions replaces the allowance of the requests the limit leaves alone, perSecond a second and burst at once, and
// returns the limiter. It is for a limiter that is not serving yet.
func (l *SourceLimiter) WithExemptions(perSecond, burst int) *SourceLimiter {
	l.exempt = NewBucket(perSecond, burst, l.clock)
	return l
}

// Exempt says whether a request that its route would leave out of the count may be left out, and spends one of the
// allowance that holds all of them together, which is the server's and not a source's: past it the request is counted like
// any other. The route asks only of a request it has found fit to leave alone, so that nothing else spends the allowance.
func (l *SourceLimiter) Exempt() bool { return l.exempt.Allow() }

// Allow says whether the request may go on, and counts it when it may. When it may not, retryAfter is a whole number of
// seconds, at least one, until it could be: what the header Retry-After carries. A request that is refused counts for
// nothing, in the source's bucket or the server's, so a source that keeps sending cannot spend what others are owed.
func (l *SourceLimiter) Allow(r *http.Request) (ok bool, retryAfter time.Duration) {
	key := sourceOf(r)
	l.mu.Lock()
	defer l.mu.Unlock()
	// The time is read under the lock: a request that read it before and then waited could store a time earlier than
	// one already stored, and the refill between the two would be given again.
	now := l.clock()

	serverCount := l.server.refilled(now, l.serverRate, l.serverMax)
	var wait time.Duration
	if serverCount < 1 {
		wait = secondsFor(1-serverCount, l.serverRate)
	}
	own, known := l.sources[key]
	count := l.burst
	if known {
		count = own.refilled(now, l.rate, l.burst)
	}
	if count < 1 {
		wait = max(wait, secondsFor(1-count, l.rate))
	}
	if wait > 0 {
		return false, wait
	}
	if !known {
		if len(l.sources) >= l.maxSources {
			if wait = l.dropOneFull(now); wait > 0 {
				return false, wait
			}
		}
		own = &tokens{}
		l.sources[key] = own
	}
	l.server = tokens{count: serverCount - 1, at: now}
	*own = tokens{count: count - 1, at: now}
	return true, 0
}

// dropOneFull forgets one source whose bucket has refilled to its burst, and says 0. With none, it says how long until
// the first of them has.
func (l *SourceLimiter) dropOneFull(now time.Time) time.Duration {
	soonest := math.Inf(1)
	for key, own := range l.sources {
		count := own.refilled(now, l.rate, l.burst)
		if count >= l.burst {
			delete(l.sources, key)
			return 0
		}
		soonest = math.Min(soonest, (l.burst-count)/l.rate)
	}
	return wholeSeconds(soonest)
}

// sourceOf is the host of the request's address. An address with no port to split is one source whole.
func sourceOf(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// secondsFor is how long a bucket that is short of need tokens takes to refill them, in whole seconds.
func secondsFor(need, perSecond float64) time.Duration { return wholeSeconds(need / perSecond) }

// maxWait is the longest a limiter says to wait: a bucket that never refills would else say a time too long to count.
const maxWait = time.Hour

func wholeSeconds(seconds float64) time.Duration {
	if math.IsNaN(seconds) || seconds >= maxWait.Seconds() {
		return maxWait
	}
	return max(time.Second, time.Duration(math.Ceil(seconds))*time.Second)
}

// Throttled is the problem a request over its source's limit is answered with, 429 request.throttled. Its title is the
// same for any wait, since the wait is the header Retry-After's; the detail says the number, for a person who reads the
// problem and not the header. The route that answers it sets Retry-After to the same whole seconds.
func Throttled(retryAfter time.Duration) *problem.Problem {
	p := problem.New(http.StatusTooManyRequests, "request.throttled",
		"Too many requests from this address: try again after the time Retry-After gives.")
	seconds := max(1, int(math.Ceil(retryAfter.Seconds())))
	noun := "seconds"
	if seconds == 1 {
		noun = "second"
	}
	p.Detail = fmt.Sprintf("Try again in %d %s.", seconds, noun)
	return p
}
