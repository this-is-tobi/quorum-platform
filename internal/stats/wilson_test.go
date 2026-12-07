package stats_test

import (
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

func TestWilsonMatchesTheVectors(t *testing.T) {
	for _, tc := range []struct {
		held, judged int
		low, high    float64
	}{
		{9, 12, 0.4677, 0.9111},
		{30, 40, 0.5981, 0.8581},
		{0, 6, 0, 0.3903},
		{20, 20, 0.8389, 1},
		{5, 5, 0.5655, 1},
	} {
		if got := stats.Wilson(tc.held, tc.judged); got != (stats.Interval{Low: tc.low, High: tc.high}) {
			t.Errorf("Wilson(%d, %d) = %+v, want %v to %v", tc.held, tc.judged, got, tc.low, tc.high)
		}
	}
	if got := stats.Wilson(0, 0); got != (stats.Interval{}) {
		t.Errorf("Wilson(0, 0) = %+v, want the zero interval, which no answer serves", got)
	}
}

func TestEveryIntervalIsWithinZeroAndOneAndHoldsItsShare(t *testing.T) {
	for judged := 1; judged <= 60; judged++ {
		for held := 0; held <= judged; held++ {
			got, share := stats.Wilson(held, judged), float64(held)/float64(judged)
			if got.Low < 0 || got.High > 1 || got.Low > got.High || got.Low > share+1e-4 || got.High < share-1e-4 {
				t.Fatalf("Wilson(%d, %d) = %+v, which does not hold the share %v within 0 to 1", held, judged, got, share)
			}
		}
	}
}
