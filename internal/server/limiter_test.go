package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/api"
)

func fromAddress(address string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/token", nil)
	r.RemoteAddr = address
	return r
}

// The limit per source is built once, with the limits Decision 9 sets, and measured by the server's clock, so that a
// route that takes it and a test that stands still agree on what a second is.
func TestTheServerBuildsTheLimitPerSourceByItsClock(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	deps := Deps{Clock: func() time.Time { return now }}.withDefaults()

	if deps.Limiter == nil {
		t.Fatal("the server builds no limit per source")
	}
	for i := range 20 {
		if ok, _ := deps.Limiter.Allow(fromAddress("192.0.2.1:40000")); !ok {
			t.Fatalf("request %d of the burst of 20 was refused", i+1)
		}
	}
	if ok, _ := deps.Limiter.Allow(fromAddress("192.0.2.1:40000")); ok {
		t.Error("the 21st request in the same second was allowed")
	}
	now = now.Add(time.Second)
	if ok, _ := deps.Limiter.Allow(fromAddress("192.0.2.1:40000")); !ok {
		t.Error("a second later the source was still refused: the limit is not measured by the server's clock")
	}
}

func TestTheServerKeepsTheLimitPerSourceItIsGiven(t *testing.T) {
	given := api.NewSourceLimiter(1, 1, 1, 1, time.Now)

	if got := (Deps{Limiter: given}).withDefaults().Limiter; got != given {
		t.Error("the server replaced the limit per source it was given")
	}
}
