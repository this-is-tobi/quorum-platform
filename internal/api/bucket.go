package api

import (
	"math"
	"sync"
	"time"
)

// Bucket allows a number of requests a second for the whole server, with a burst of
// at most so many at once, refilled by the clock it is given: what bounds a route
// anyone may call, the policy's reports or a sign-in begun.
type Bucket struct {
	mu     sync.Mutex
	now    func() time.Time
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

// NewBucket allows perSecond requests a second, and burst at once, starting full.
func NewBucket(perSecond, burst int, now func() time.Time) *Bucket {
	return &Bucket{now: now, rate: float64(perSecond), burst: float64(burst), tokens: float64(burst), last: now()}
}

// Allow says whether one more request is allowed now, and counts it when it is.
func (b *Bucket) Allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if t := b.now(); t.After(b.last) {
		b.tokens = math.Min(b.burst, b.tokens+t.Sub(b.last).Seconds()*b.rate)
		b.last = t
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
