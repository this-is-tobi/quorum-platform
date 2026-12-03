//go:build !race

package ingest_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// The race detector slows what it watches by a factor that depends on the machine, so a bound on
// a time is no bound under it: this test is built without it, and run by `make test-perf` and by
// a job of CI's own (Decision 45).

func TestIngestOfRunCSizeTakesUnderTwoSecondsAtP95(t *testing.T) {
	const (
		uploads = 20
		bound   = 2 * time.Second
	)
	body, err := os.ReadFile(filepath.Join("testdata", "run-c-size.json"))
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, platformtest.Options{})
	for i := range uploads {
		e.AddProject(fmt.Sprintf("size-%02d", i))
	}

	// Each upload is into a project of its own, so each makes its 133 findings: the work of a first run.
	took := make([]time.Duration, uploads)
	for i := range uploads {
		started := time.Now()
		rec := e.upload(fmt.Sprintf("size-%02d", i), body)
		took[i] = time.Since(started)
		if rec.Code != http.StatusCreated {
			t.Fatalf("upload %d answered %d %q, want 201", i+1, rec.Code, rec.Body)
		}
	}

	slices.Sort(took)
	// The 95th percentile of 20 samples, by the nearest rank: the 19th.
	p95 := took[uploads*95/100-1]
	t.Logf("20 uploads of run C's size: median %v, p95 %v, slowest %v", took[uploads/2], p95, took[uploads-1])
	if p95 >= bound {
		t.Errorf("the 95th percentile of %d uploads is %v, want under %v", uploads, p95, bound)
	}
	if n := e.count("select count(*) from findings"); n != uploads*133 {
		t.Errorf("the projects hold %d findings, want %d: each upload was read whole", n, uploads*133)
	}
	if n := e.count("select count(*) from votes"); n != uploads*133*3 {
		t.Errorf("the projects hold %d votes, want %d", n, uploads*133*3)
	}
}
