package api

import (
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

// AtMost is a middleware that lets that many requests of an operation be served at once, and answers one more with a refusal,
// before anything of it is read. A request holds its place until its answer is written.
func AtMost(places int, refusal func() *problem.Problem) func(huma.Context, func(huma.Context)) {
	held := make(chan struct{}, places)
	return func(ctx huma.Context, next func(huma.Context)) {
		select {
		case held <- struct{}{}:
			defer func() { <-held }()
			next(ctx)
		default:
			_, w := humago.Unwrap(ctx)
			problem.Write(w, refusal())
		}
	}
}

// SentWithin is a middleware that ends the connection of a request whose answer is not made and sent within a time, so that a
// client that reads nothing holds a place of AtMost no longer than that. The server sets no such time by itself. It lifts this one
// once the end of the answer is sent, which is after this middleware has returned, so nothing lifts it here.
func SentWithin(limit time.Duration) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		_, w := humago.Unwrap(ctx)
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(limit)); err != nil {
			panic("the server's connection takes no deadline: " + err.Error())
		}
		next(ctx)
	}
}
