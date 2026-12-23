package labels_test

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/labels"
)

// The people and the two findings of the tables: the second finding was merged into the first.
var (
	ada, ben, cleo, dan = uuid.UUID{1}, uuid.UUID{2}, uuid.UUID{3}, uuid.UUID{4}
	canonical, alias    = uuid.UUID{0xc}, uuid.UUID{0xa}
)

// said is a word of a person on the finding, at a minute of the day.
func said(person uuid.UUID, stage, answer string, minute int) labels.Word {
	return labels.Word{ID: uuid.New(), Person: person, Finding: canonical, Stage: stage, Answer: answer, At: time.Date(2026, 12, 23, 9, minute, 0, 0, time.UTC)}
}

func ofAlias(w labels.Word) labels.Word {
	w.Finding = alias
	return w
}

const (
	blind   = labels.Blind
	revised = labels.Revised
	judged  = labels.Judged
)

func TestTheLabelOfWhatPeopleSaid(t *testing.T) {
	for name, tc := range map[string]struct {
		words []labels.Word
		want  labels.Label
		none  bool
	}{
		"nobody":                   {none: true},
		"one":                      {words: []labels.Word{said(ada, blind, "true", 1)}, want: labels.Label{True: true, Blind: true, People: 1}},
		"one who says it is false": {words: []labels.Word{said(ada, blind, "false", 1)}, want: labels.Label{Blind: true, People: 1}},
		"one who cannot tell":      {words: []labels.Word{said(ada, blind, "unsure", 1)}, none: true},
		"one who says it is true and not exploitable": {words: []labels.Word{said(ada, blind, "not-exploitable", 1)}, none: true},
		"two who agree":  {words: []labels.Word{said(ada, blind, "true", 1), said(ben, blind, "true", 2)}, want: labels.Label{True: true, Blind: true, People: 2}},
		"two who do not": {words: []labels.Word{said(ada, blind, "true", 1), said(ben, blind, "false", 2)}, want: labels.Label{People: 2}, none: true},
		"a third who settles": {
			words: []labels.Word{said(ada, blind, "true", 1), said(ben, blind, "false", 2), said(cleo, blind, "false", 3)},
			want:  labels.Label{Blind: true, Settled: true, People: 3},
		},
		"a third who cannot tell": {words: []labels.Word{said(ada, blind, "true", 1), said(ben, blind, "false", 2), said(cleo, blind, "unsure", 3)}, want: labels.Label{People: 2}, none: true},
		"two against two": {
			words: []labels.Word{said(ada, blind, "true", 1), said(ben, blind, "false", 2), said(cleo, blind, "false", 3), said(dan, blind, "true", 4)}, want: labels.Label{People: 4}, none: true,
		},
		"a changed answer":                 {words: []labels.Word{said(ada, blind, "true", 1), said(ada, revised, "false", 2)}, want: labels.Label{People: 1}},
		"an answer changed to cannot tell": {words: []labels.Word{said(ada, blind, "true", 1), said(ada, revised, "unsure", 2)}, none: true},
		"a change that makes two agree is not blind": {
			words: []labels.Word{said(ada, blind, "true", 1), said(ben, blind, "false", 2), said(ada, revised, "false", 3)}, want: labels.Label{People: 2},
		},
		"a change that makes two disagree": {
			words: []labels.Word{said(ada, blind, "true", 1), said(ben, blind, "true", 2), said(ben, revised, "false", 3)}, want: labels.Label{People: 2}, none: true,
		},
		"a judgement": {words: []labels.Word{said(ada, judged, "true", 1)}, want: labels.Label{True: true, People: 1}},
		"a judgement and a blind answer that agree": {
			words: []labels.Word{said(ada, blind, "true", 1), said(ben, judged, "true", 2)}, want: labels.Label{True: true, Blind: true, People: 2},
		},
		"a judgement and a blind answer that do not": {words: []labels.Word{said(ada, blind, "true", 1), said(ben, judged, "false", 2)}, want: labels.Label{People: 2}, none: true},
		"a judgement that settles what two answered blind": {
			words: []labels.Word{said(ada, blind, "true", 1), said(ben, blind, "false", 2), said(cleo, judged, "true", 3)}, want: labels.Label{True: true, Settled: true, People: 3},
		},
		"a judgement of one who also answered": {words: []labels.Word{said(ada, blind, "false", 1), said(ada, judged, "true", 2)}, want: labels.Label{Blind: true, People: 1}},
		"an alias's answer":                    {words: []labels.Word{ofAlias(said(ada, blind, "true", 1)), said(ben, blind, "true", 2)}, want: labels.Label{True: true, Blind: true, People: 2}},
		"one person's answers of the finding and of its alias: the first stays": {
			words: []labels.Word{said(ada, blind, "false", 5), ofAlias(said(ada, blind, "true", 1))}, want: labels.Label{True: true, Blind: true, People: 1},
		},
		"a change of the later of one person's two answers is no word": {
			words: []labels.Word{ofAlias(said(ada, blind, "true", 1)), said(ada, blind, "true", 2), said(ada, revised, "false", 3)}, want: labels.Label{True: true, Blind: true, People: 1},
		},
		"one person's judgements of the finding and of its alias: the last holds": {
			words: []labels.Word{said(ada, judged, "false", 5), ofAlias(said(ada, judged, "true", 1))}, want: labels.Label{People: 1},
		},
	} {
		t.Run(name, func(t *testing.T) {
			// What was said is read in no order that the label may count on.
			for range 5 {
				got, ok := labels.Of(tc.words)
				if ok == tc.none || got != tc.want {
					t.Fatalf("Of(%+v) = %+v, %v, want %+v, %v", tc.words, got, ok, tc.want, !tc.none)
				}
				rand.Shuffle(len(tc.words), func(i, j int) { tc.words[i], tc.words[j] = tc.words[j], tc.words[i] })
			}
		})
	}
}

func TestKappaByHand(t *testing.T) {
	for _, tc := range []struct {
		a, b, c, d int
		want       float64
		undefined  bool
	}{
		{a: 20, b: 5, c: 10, d: 15, want: 0.40},
		{a: 25, d: 25, want: 1},
		{b: 25, c: 25, want: -1},
		// Everybody said true, or everybody false: chance alone would agree on every one.
		{a: 50, undefined: true},
		{d: 50, undefined: true},
		{undefined: true},
		// The first always true, the second half the time: the two agree as often as chance does.
		{a: 25, b: 25, want: 0},
	} {
		got, ok := labels.Kappa(tc.a, tc.b, tc.c, tc.d)
		if ok == tc.undefined || math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("Kappa(%d, %d, %d, %d) = %v, %v, want %v, %v", tc.a, tc.b, tc.c, tc.d, got, ok, tc.want, !tc.undefined)
		}
	}
}

func TestThePairIsTheFirstTwoBlindAnswers(t *testing.T) {
	early, late := said(cleo, blind, "true", 1), said(ada, blind, "false", 1)
	early.ID, late.ID = uuid.UUID{1}, uuid.UUID{2}
	for name, tc := range map[string]struct {
		words []labels.Word
		want  labels.LabelPairs
	}{
		"one person":     {[]labels.Word{said(ada, blind, "true", 1)}, labels.LabelPairs{}},
		"both true":      {[]labels.Word{said(ada, blind, "true", 1), said(ben, blind, "true", 2)}, labels.LabelPairs{BothTrue: 1}},
		"both false":     {[]labels.Word{said(ada, blind, "false", 1), said(ben, blind, "false", 2)}, labels.LabelPairs{BothFalse: 1}},
		"the first true": {[]labels.Word{said(ben, blind, "false", 2), said(ada, blind, "true", 1)}, labels.LabelPairs{FirstTrue: 1}},
		"the second true, whatever a third said": {
			[]labels.Word{said(cleo, blind, "false", 3), said(ben, blind, "true", 2), said(ada, blind, "false", 1)}, labels.LabelPairs{SecondTrue: 1},
		},
		"at one time, by the answers' ids": {[]labels.Word{late, early}, labels.LabelPairs{FirstTrue: 1}},
		"before a change": {
			[]labels.Word{said(ada, blind, "true", 1), said(ben, blind, "false", 2), said(ben, revised, "true", 3)}, labels.LabelPairs{FirstTrue: 1},
		},
		"no judgement":                 {[]labels.Word{said(ada, blind, "true", 1), said(ben, judged, "true", 2)}, labels.LabelPairs{}},
		"one who cannot tell":          {[]labels.Word{said(ada, blind, "true", 1), said(ben, blind, "unsure", 2)}, labels.LabelPairs{LeftOut: 1}},
		"one who says not exploitable": {[]labels.Word{said(ada, blind, "not-exploitable", 1), said(ben, blind, "true", 2)}, labels.LabelPairs{LeftOut: 1}},
		"two after one who cannot tell": {
			[]labels.Word{said(ada, blind, "unsure", 1), said(ben, blind, "true", 2), said(cleo, blind, "true", 3)}, labels.LabelPairs{BothTrue: 1},
		},
		"one person's two answers are no pair": {[]labels.Word{said(ada, blind, "true", 1), ofAlias(said(ada, blind, "false", 2))}, labels.LabelPairs{}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := labels.ProgressOf([]labels.Said{{Words: tc.words}}).Pairs; got != tc.want {
				t.Errorf("the pairs are %+v, want %+v", got, tc.want)
			}
		})
	}
}

// pairs is as many findings as asked, each answered blind by two people.
func pairs(n int, first, second string) []labels.Said {
	out := make([]labels.Said, n)
	for i := range out {
		out[i].Words = []labels.Word{said(ada, blind, first, 1), said(ben, blind, second, 2)}
	}
	return out
}

func TestTheProgressCountsTheLabels(t *testing.T) {
	findings := pairs(12, "true", "true")
	findings = append(findings, pairs(9, "false", "false")...)
	findings = append(findings, pairs(5, "true", "false")...)
	findings = append(findings, pairs(3, "false", "true")...)
	findings = append(findings,
		labels.Said{Words: []labels.Word{said(ada, judged, "true", 1)}},
		labels.Said{Words: []labels.Word{said(ada, blind, "unsure", 1)}},
		labels.Said{Words: []labels.Word{said(ada, blind, "true", 1), said(ada, revised, "false", 2)}},
	)
	got := labels.ProgressOf(findings)
	want := labels.LabelProgress{
		True: 13, False: 10, Blind: 21, Disagreements: 8,
		Target: labels.LabelTarget{From: 150, To: 170},
		Pairs:  labels.LabelPairs{BothTrue: 12, BothFalse: 9, FirstTrue: 5, SecondTrue: 3}, MinPairs: 30,
	}
	if got != want {
		t.Errorf("the progress is %+v, want %+v, with no kappa of 29 pairs", got, want)
	}

	// One more pair makes 30: 12 and 9 agree with one more, of the corrected agreement of the four counts.
	got = labels.ProgressOf(append(findings, pairs(1, "false", "false")...))
	if by, _ := labels.Kappa(12, 5, 3, 10); got.Kappa == nil || *got.Kappa != by {
		t.Errorf("the kappa of 30 pairs is %v, want %v", got.Kappa, by)
	}
	if got := labels.ProgressOf(pairs(31, "true", "true")); got.Kappa != nil || got.Pairs.BothTrue != 31 {
		t.Errorf("31 pairs all true answer %+v, want no kappa: it is undefined", got)
	}
}
