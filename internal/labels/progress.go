package labels

import (
	"context"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// MinPairs is how many findings two people must have answered blind before their agreement is corrected for chance: on a handful, it
// swings on one answer.
const MinPairs = 30

// How many findings labelled true it takes to show that a change to the panel loses none, within a margin of 10 points.
const (
	targetFrom = 150
	targetTo   = 170
)

// LabelProgress is how many findings of a project people labelled, and how far two of them agree. It names nobody, and no finding.
type LabelProgress struct {
	True          int         `json:"true" doc:"How many findings are labelled true: more of the people who answered or judged them say so than say false."`
	False         int         `json:"false" doc:"How many are labelled false."`
	Blind         int         `json:"blind" doc:"How many of both are blind: the answers given before the verdict was shown give the same label alone."`
	Target        LabelTarget `json:"target" doc:"How many findings labelled true a measurement of the panel needs."`
	Pairs         LabelPairs  `json:"pairs" doc:"The findings two people or more answered blind, by what the first two of them said before any change."`
	MinPairs      int         `json:"minPairs" doc:"30: with fewer pairs there is no kappa."`
	Kappa         *float64    `json:"kappa,omitempty" doc:"Cohen's kappa of the pairs, from -1 to 1: their agreement beyond what chance gives. Absent for fewer pairs than minPairs, and when everybody gave one answer, where it is undefined."`
	Disagreements int         `json:"disagreements" doc:"How many findings as many people say are true as false, which have no label until one more person says."`
}

// LabelTarget is a range of findings labelled true.
type LabelTarget struct {
	From int `json:"from" doc:"The fewest."`
	To   int `json:"to" doc:"The most it needs."`
}

// LabelPairs is what the first two people said of each finding.
type LabelPairs struct {
	BothTrue   int `json:"bothTrue" doc:"Both said true."`
	BothFalse  int `json:"bothFalse" doc:"Both said false."`
	FirstTrue  int `json:"firstTrue" doc:"The first said true and the second false."`
	SecondTrue int `json:"secondTrue" doc:"The first said false and the second true."`
	LeftOut    int `json:"leftOut" doc:"The findings two people or more answered blind and fewer than two of them with true or false, which are no pair."`
}

func (p LabelPairs) count() int { return p.BothTrue + p.BothFalse + p.FirstTrue + p.SecondTrue }

// add counts a finding by its first two blind answers of true or false.
func (p *LabelPairs) add(words []Word) {
	blind := firstBlind(words)
	var said []bool
	for _, w := range blind {
		if w.Answer == "true" || w.Answer == "false" {
			said = append(said, w.Answer == "true")
		}
	}
	switch {
	case len(blind) < 2:
	case len(said) < 2:
		p.LeftOut++
	case said[0] && said[1]:
		p.BothTrue++
	case said[0]:
		p.FirstTrue++
	case said[1]:
		p.SecondTrue++
	default:
		p.BothFalse++
	}
}

// Kappa is Cohen's kappa of two people who said true or false of the same findings: a both true, b the first true and the second
// false, c the reverse, d both false. None when chance alone would have them agree on every one, as it would when everybody gives one
// answer, or of no finding.
func Kappa(a, b, c, d int) (float64, bool) {
	if a+b+c+d == 0 {
		return 0, false
	}
	n := float64(a + b + c + d)
	agreed := float64(a+d) / n
	chance := (float64(a+b)*float64(a+c) + float64(c+d)*float64(b+d)) / (n * n)
	if chance == 1 {
		return 0, false
	}
	return (agreed - chance) / (1 - chance), true
}

// ProgressOf counts the labels of findings, each by every word said of it.
func ProgressOf(findings []Said) LabelProgress {
	out := LabelProgress{Target: LabelTarget{From: targetFrom, To: targetTo}, MinPairs: MinPairs}
	for _, said := range findings {
		out.Pairs.add(said.Words)
		label, ok := Of(said.Words)
		switch {
		case ok && label.True:
			out.True++
		case ok:
			out.False++
		case label.People > 0:
			out.Disagreements++
		}
		if label.Blind {
			out.Blind++
		}
	}
	if out.Pairs.count() >= MinPairs {
		if kappa, ok := Kappa(out.Pairs.BothTrue, out.Pairs.FirstTrue, out.Pairs.SecondTrue, out.Pairs.BothFalse); ok {
			out.Kappa = &kappa
		}
	}
	return out
}

// Said is a finding with every word people said of it.
type Said struct {
	Finding uuid.UUID
	Words   []Word
}

// SaidIn is what people said of the findings of a project, a finding each that somebody spoke of.
func SaidIn(ctx context.Context, q *db.Queries, project uuid.UUID) ([]Said, error) {
	rows, err := q.LabelWords(ctx, project)
	if err != nil {
		return nil, err
	}
	// The rows come finding by finding.
	var findings []Said
	for _, row := range rows {
		if len(findings) == 0 || findings[len(findings)-1].Finding != row.Finding {
			findings = append(findings, Said{Finding: row.Finding})
		}
		last := &findings[len(findings)-1]
		last.Words = append(last.Words, Word{ID: row.ID, Person: row.Person, Finding: row.SaidOf, Stage: row.Stage, Answer: row.Answer, At: row.At})
	}
	return findings, nil
}

// progress is how far a project's labels are.
func progress(ctx context.Context, q *db.Queries, project string) (LabelProgress, error) {
	id, err := projectOf(ctx, q, project)
	if err != nil {
		return LabelProgress{}, err
	}
	said, err := SaidIn(ctx, q, id)
	if err != nil {
		return LabelProgress{}, err
	}
	return ProgressOf(said), nil
}
