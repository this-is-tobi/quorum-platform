//go:build !race

package tokens_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// The race detector slows what it watches by a factor that depends on the machine, so a bound on a time is no bound under
// it: this test is built without it, and run by `make test-perf` and by a job of CI's own (Decision 45).

// The design's bound for a result of the size of run C, 2 seconds at the 95th percentile, holds for what a CI job does: it
// exchanges its token and posts the result, the exchange's verification of the token and its write included. The CI's own
// signing of the token is the forge's and is left out.
func TestSubmitOfRunCSizeThroughTheExchangeTakesUnderTwoSecondsAtP95(t *testing.T) {
	const (
		rounds = 20
		bound  = 2 * time.Second
	)
	raw, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "run-c-size.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	meta, _ := doc["meta"].(map[string]any)
	e := newEnv(t)

	took := make([]time.Duration, rounds)
	for i := range rounds {
		// A result of its own each round, so that none is a run of the project already.
		meta["durationMs"] = float64(1000 + i)
		body, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		form := e.form(e.token())

		started := time.Now()
		answer := issued(t, e.exchange(form))
		rec := e.submit(answer.AccessToken, slug, body)
		took[i] = time.Since(started)

		if rec.Code != http.StatusCreated {
			t.Fatalf("submission %d answered %d %q, want 201", i+1, rec.Code, rec.Body)
		}
		// The next round is a second later, as the source's allowance counts it.
		e.clock.Advance(time.Second)
	}

	slices.Sort(took)
	// The 95th percentile of 20 samples, by the nearest rank: the 19th.
	p95 := took[rounds*95/100-1]
	t.Logf("%d submissions of run C's size, each an exchange and an upload: median %v, p95 %v, slowest %v", rounds, took[rounds/2], p95, took[rounds-1])
	if p95 >= bound {
		t.Errorf("the 95th percentile of %d submissions is %v, want under %v", rounds, p95, bound)
	}
	if n := e.count("select count(*) from runs where provenance = 'ci'"); n != rounds {
		t.Errorf("the project holds %d runs of a CI job, want %d", n, rounds)
	}
}
