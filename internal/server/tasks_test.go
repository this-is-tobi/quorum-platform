package server

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// A panic of a goroutine that nothing recovers ends the process, and with it every request it was answering.
func TestATaskThatPanicsIsLoggedAndBegunAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		began := time.Now()
		var runs []time.Duration

		keepRunning(t.Context(), slog.New(slog.NewJSONHandler(&logs, nil)), time.Minute, "reading what is stored", func() {
			runs = append(runs, time.Since(began))
			if len(runs) < 3 {
				panic("no such row")
			}
		})

		if len(runs) != 3 || runs[1] != time.Minute || runs[2] != 2*time.Minute {
			t.Errorf("the task ran at %v, want at once and a minute after each panic, and no more once it returned", runs)
		}
		lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
		if len(lines) != 2 {
			t.Fatalf("the log holds %q, want a line for each panic", lines)
		}
		for _, want := range []string{`"level":"ERROR"`, `"task":"reading what is stored"`, "panic: no such row", "tasks_test.go"} {
			if !strings.Contains(lines[0], want) {
				t.Errorf("the log holds %s, want %s in it", lines[0], want)
			}
		}
	})
}

func TestATaskThatPanickedIsNotBegunAgainOnceTheServerStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()
		runs := 0

		keepRunning(ctx, slog.New(slog.DiscardHandler), time.Minute, "a task", func() {
			runs++
			panic("no such row")
		})

		if runs != 1 {
			t.Errorf("the task ran %d times, want once", runs)
		}
	})
}
