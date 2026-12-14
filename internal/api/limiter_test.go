package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// The limits Decision 9 sets: 60 a minute for a source with a burst of 20, 600 a minute for the whole server, and
// at most 10 000 sources remembered.
const (
	perMinute  = 60
	burst      = 20
	total      = 600
	maxSources = 10000
)

func newClock() *platformtest.Clock {
	return platformtest.NewClock(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
}

func requestFrom(remoteAddr string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/token", nil)
	r.RemoteAddr = remoteAddr
	return r
}

// from is the address of the nth source: a test needs more of them than a documentation range holds.
func from(n int) string {
	return fmt.Sprintf("10.%d.%d.%d:40000", n>>16&0xff, n>>8&0xff, n&0xff)
}

func TestTheLimiterRefusesASourceOverItsRate(t *testing.T) {
	clock := newClock()
	limiter := api.NewSourceLimiter(perMinute, burst, total, maxSources, clock.Now)

	// The source is the host: each request comes from another port, as each connection does.
	for i := 1; i <= burst; i++ {
		if ok, _ := limiter.Allow(requestFrom(fmt.Sprintf("192.0.2.1:%d", 40000+i))); !ok {
			t.Fatalf("request %d of the burst was refused", i)
		}
	}
	ok, retryAfter := limiter.Allow(requestFrom("192.0.2.1:50000"))

	if ok {
		t.Fatal("the 21st request in the same second was allowed")
	}
	if retryAfter <= 0 || retryAfter%time.Second != 0 {
		t.Errorf("retry after %s, want a positive whole number of seconds", retryAfter)
	}
	if ok, _ := limiter.Allow(requestFrom("192.0.2.2:40000")); !ok {
		t.Error("another source was refused for the first one's requests")
	}

	clock.Advance(retryAfter)
	if ok, _ := limiter.Allow(requestFrom("192.0.2.1:50001")); !ok {
		t.Errorf("the source was still refused after the %s it was told to wait", retryAfter)
	}
	if ok, _ := limiter.Allow(requestFrom("192.0.2.1:50002")); ok {
		t.Error("a second request was allowed on the one token the wait refilled")
	}
}

// A request that read an earlier time than another must not store it after the other's: the bucket's time would go back,
// and the refill of the time between would be given twice. The clock is read under the lock, so that the readings and the
// writes come in one order. Here the first request is slow to read its time, and the second comes in meanwhile and is
// later: it must wait for the first, and the bucket must end at its time.
func TestTheLimiterReadsTheClockUnderItsLock(t *testing.T) {
	first := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	later := first.Add(10 * time.Second)
	var armed atomic.Bool
	var reads atomic.Int32
	reading, secondDone := make(chan struct{}), make(chan struct{})
	clock := func() time.Time {
		if !armed.Load() {
			return first
		}
		if reads.Add(1) > 1 {
			return later
		}
		close(reading)
		select {
		case <-secondDone:
		case <-time.After(500 * time.Millisecond):
		}
		return first
	}
	limiter := api.NewSourceLimiter(perMinute, burst, total, maxSources, clock)
	armed.Store(true)

	var requests sync.WaitGroup
	requests.Go(func() { limiter.Allow(requestFrom("192.0.2.1:40000")) })
	<-reading
	requests.Go(func() {
		limiter.Allow(requestFrom("192.0.2.1:40001"))
		close(secondDone)
	})
	requests.Wait()

	// Both requests spent a token, the second at the later time, which is every reading from here on.
	allowed := 0
	for allowed < 2*burst {
		if ok, _ := limiter.Allow(requestFrom("192.0.2.1:40002")); !ok {
			break
		}
		allowed++
	}
	if allowed != burst-1 {
		t.Errorf("%d more requests were allowed at the later time, want %d: the bucket holds what it had at that time, less the one request", allowed, burst-1)
	}
}

func TestTheLimiterHoldsTheWholeServer(t *testing.T) {
	clock := newClock()
	limiter := api.NewSourceLimiter(perMinute, burst, total, maxSources, clock.Now)

	for i := 1; i <= total; i++ {
		if ok, _ := limiter.Allow(requestFrom(from(i))); !ok {
			t.Fatalf("request %d of %d, each from a source of its own, was refused", i, total)
		}
	}
	ok, retryAfter := limiter.Allow(requestFrom(from(total + 1)))

	if ok {
		t.Fatalf("request %d was allowed: the server holds %d a minute", total+1, total)
	}
	if retryAfter <= 0 || retryAfter%time.Second != 0 {
		t.Errorf("retry after %s, want a positive whole number of seconds", retryAfter)
	}
	clock.Advance(retryAfter)
	if ok, _ := limiter.Allow(requestFrom(from(total + 1))); !ok {
		t.Errorf("the server still refused after the %s it said to wait", retryAfter)
	}
}

func TestARefusedRequestSpendsNothingOfTheServersAllowance(t *testing.T) {
	limiter := api.NewSourceLimiter(perMinute, burst, total, maxSources, newClock().Now)
	for range burst {
		limiter.Allow(requestFrom("192.0.2.1:40000"))
	}

	for range 1000 {
		if ok, _ := limiter.Allow(requestFrom("192.0.2.1:40000")); ok {
			t.Fatal("a source over its rate was allowed")
		}
	}

	// Of the 600 the server allows, the first source spent 20, and the thousand refusals spent none.
	for i := 1; i <= total-burst; i++ {
		if ok, _ := limiter.Allow(requestFrom(from(i))); !ok {
			t.Fatalf("source %d was refused: a source's refused requests spent the server's allowance", i)
		}
	}
	if ok, _ := limiter.Allow(requestFrom(from(total))); ok {
		t.Error("a request past the server's 600 was allowed")
	}
}

// The requests a route leaves out of the count are held to an allowance of their own, for the server as a whole: 1,200 a minute,
// with 100 at once, and what is past it is no longer left alone. Nothing of it is a source's, and it spends nothing of theirs.
func TestTheLimiterLeavesAloneAtMostItsAllowance(t *testing.T) {
	clock := newClock()
	limiter := api.NewSourceLimiter(perMinute, burst, total, maxSources, clock.Now)

	for i := range 100 {
		if !limiter.Exempt() {
			t.Fatalf("request %d of the 100 at once was not left alone", i+1)
		}
	}
	if limiter.Exempt() {
		t.Error("the 101st request at once was left alone: the allowance has a burst of 100")
	}
	clock.Advance(time.Second)
	for i := range 20 {
		if !limiter.Exempt() {
			t.Fatalf("request %d of the 20 a second it refills was not left alone", i+1)
		}
	}
	if limiter.Exempt() {
		t.Error("the 21st request in a second was left alone: the allowance refills 1,200 a minute")
	}
	for range burst {
		if ok, _ := limiter.Allow(requestFrom("192.0.2.1:40000")); !ok {
			t.Fatal("a source's own allowance was spent by the requests that were left alone")
		}
	}
}

func TestTheAllowanceOfWhatIsLeftAloneCanBeReplaced(t *testing.T) {
	limiter := api.NewSourceLimiter(perMinute, burst, total, maxSources, newClock().Now).WithExemptions(1, 3)

	for range 3 {
		limiter.Exempt()
	}

	if limiter.Exempt() {
		t.Error("a limiter given an allowance of 3 left a fourth request alone")
	}
}

func TestTheLimiterHoldsAtMostItsSources(t *testing.T) {
	clock := newClock()
	limiter := api.NewSourceLimiter(perMinute, burst, total, 3, clock.Now)
	// Each source has spent a token, so none has refilled to its burst and none can be forgotten.
	for i := 1; i <= 3; i++ {
		if ok, _ := limiter.Allow(requestFrom(from(i))); !ok {
			t.Fatalf("source %d was refused", i)
		}
	}

	ok, retryAfter := limiter.Allow(requestFrom(from(4)))

	if ok {
		t.Fatal("a fourth source was allowed with three held and none full")
	}
	if retryAfter <= 0 || retryAfter%time.Second != 0 {
		t.Errorf("retry after %s, want a positive whole number of seconds: the wait for a source to refill", retryAfter)
	}
	if ok, _ := limiter.Allow(requestFrom(from(1))); !ok {
		t.Error("a source the limiter holds was refused because the map is full")
	}

	clock.Advance(retryAfter)
	if ok, _ := limiter.Allow(requestFrom(from(4))); !ok {
		t.Errorf("the new source was still refused after the %s it was told to wait", retryAfter)
	}
}

// A full map is not a shut service: a source whose bucket has refilled to its burst holds nothing a new one would
// not, so it is dropped to make room, and only a source that is still spending is kept.
func TestAFullMapDropsASourceThatHasRefilledToItsBurstToMakeRoom(t *testing.T) {
	clock := newClock()
	limiter := api.NewSourceLimiter(perMinute, burst, total, 3, clock.Now)
	for range burst {
		limiter.Allow(requestFrom(from(1)))
	}
	limiter.Allow(requestFrom(from(2)))
	limiter.Allow(requestFrom(from(3)))
	// A second on: the first source has one token and is not full, the other two are at their burst again.
	clock.Advance(time.Second)

	if ok, _ := limiter.Allow(requestFrom(from(4))); !ok {
		t.Fatal("a new source was refused with two of the three held sources full")
	}

	// The source that was spending was not the one dropped: it has its one token, and no more.
	if ok, _ := limiter.Allow(requestFrom(from(1))); !ok {
		t.Fatal("the source that was spending was refused its one token")
	}
	if ok, _ := limiter.Allow(requestFrom(from(1))); ok {
		t.Error("the source that was spending was allowed a second request: it was forgotten, and began again at its burst")
	}
	// One source was dropped for the fourth, and one more is dropped for a fifth: the other of the two that were full.
	if ok, _ := limiter.Allow(requestFrom(from(5))); !ok {
		t.Error("a fifth source was refused with one source full among the three held")
	}
	// Now the three held are all spending, and a sixth is refused: the map never holds more than 3.
	if ok, _ := limiter.Allow(requestFrom(from(6))); ok {
		t.Error("a sixth source was allowed with none full: the map holds more than 3 sources")
	}
}

func TestTheLimiterReadsNoForwardedHeader(t *testing.T) {
	limiter := api.NewSourceLimiter(perMinute, burst, total, maxSources, newClock().Now)
	for i := range burst {
		r := requestFrom("192.0.2.1:40000")
		r.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i))
		r.Header.Set("Forwarded", fmt.Sprintf("for=198.51.100.%d", i))
		if ok, _ := limiter.Allow(r); !ok {
			t.Fatalf("request %d of the burst was refused", i+1)
		}
	}

	r := requestFrom("192.0.2.1:40000")
	r.Header.Set("X-Forwarded-For", "198.51.100.200")
	if ok, _ := limiter.Allow(r); ok {
		t.Error("a header another address was written in gave the source a bucket of its own")
	}
}

func TestTheLimiterKeepsASourceWithNoPortAndAnIPv6HostWhole(t *testing.T) {
	limiter := api.NewSourceLimiter(perMinute, burst, total, maxSources, newClock().Now)

	for _, addr := range []string{"192.0.2.1", "[2001:db8::1]:40000"} {
		for i := range burst {
			if ok, _ := limiter.Allow(requestFrom(addr)); !ok {
				t.Fatalf("%s: request %d of the burst was refused", addr, i+1)
			}
		}
		if ok, _ := limiter.Allow(requestFrom(addr)); ok {
			t.Errorf("%s: the 21st request was allowed: a request whose address cannot be split is limited as one source", addr)
		}
	}
}

func TestThrottledIsTheProblemOfARequestFromAnAddressOverItsLimit(t *testing.T) {
	problem := api.Throttled(30 * time.Second)

	if problem.Status != http.StatusTooManyRequests || problem.Code != "request.throttled" {
		t.Errorf("status %d code %q, want 429 request.throttled", problem.Status, problem.Code)
	}
	if want := "Too many requests from this address: try again after the time Retry-After gives."; problem.Title != want {
		t.Errorf("title %q, want %q", problem.Title, want)
	}
	for wait, want := range map[time.Duration]string{time.Second: "Try again in 1 second.", 30 * time.Second: "Try again in 30 seconds."} {
		if got := api.Throttled(wait).Detail; got != want {
			t.Errorf("detail for %s is %q, want %q: the number the title leaves to the header", wait, got, want)
		}
	}
}
