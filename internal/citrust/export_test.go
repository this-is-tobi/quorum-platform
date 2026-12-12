package citrust

import (
	"testing"
	"time"
)

// Waiting is how many callers wait on the issuer's fetch of its keys.
func (v *Verifier) Waiting(issuer string) int { return int(v.keys[issuer].waiting.Load()) }

// SetFetchTimeout shortens the timeout of the verifiers made from now on, until the test ends.
func SetFetchTimeout(t testing.TB, d time.Duration) {
	t.Helper()
	was := fetchTimeout
	fetchTimeout = d
	t.Cleanup(func() { fetchTimeout = was })
}
