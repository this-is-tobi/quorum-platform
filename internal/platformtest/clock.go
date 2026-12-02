package platformtest

import (
	"sync"
	"time"
)

// Clock is the platform's time, which a test moves: hand its Now to what takes a clock.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock is a clock that stands at now until it is advanced.
func NewClock(now time.Time) *Clock { return &Clock{now: now} }

// NewClockWithNanoseconds is a clock at the real time with a part under a microsecond, on
// purpose. PostgreSQL keeps a time to the microsecond, so a time the platform writes
// without taking it at that precision reads back as another: Linux's clock counts
// nanoseconds and macOS's does not, and this clock makes every machine see what Linux's
// would. The real time, since a provider signs its ID tokens by it.
func NewClockWithNanoseconds() *Clock {
	return NewClock(time.Now().Truncate(time.Microsecond).Add(789 * time.Nanosecond))
}

// Now is the time the clock stands at.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock on by d.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}
