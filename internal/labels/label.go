package labels

import (
	"bytes"
	"cmp"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Judged is the stage of a word that is no answer: the judgement that holds, which a person made where the verdict is shown.
const Judged = "judged"

// Word is one thing a person said of whether a finding's claim is true, at a stage: Blind, Revised or Judged.
type Word struct {
	ID     uuid.UUID
	Person uuid.UUID
	// Finding is the finding they said it of, which is another than the one it counts for when it was merged into that one since.
	Finding uuid.UUID
	Stage   string
	Answer  string
	At      time.Time
}

// Label is what people made of a finding's claim.
type Label struct {
	True bool
	// Blind says that the blind answers alone, as they were before any was changed, give the same label.
	Blind bool
	// Settled says that people disagreed, and that most of them said this.
	Settled bool
	// People is how many said true or false.
	People int
}

// Of is the label of a finding, from every word said of it: what most people say. It is none when nobody said true or false, or as many
// said the one as the other, and People then says how many disagree. Each person has one word: what they answered blind, or what they changed that to, or else the judgement
// they made.
func Of(words []Word) (Label, bool) {
	blind := firstBlind(words)
	word := map[uuid.UUID]string{}
	for _, w := range inOrder(words) {
		first, answered := blind.of(w.Person)
		switch {
		// Of two judgements, of a finding and of one merged into it, the last holds. An answer comes before either.
		case !answered:
			word[w.Person] = w.Answer
		case w.ID == first.ID && w.Stage == Blind, w.Stage == Revised && w.Finding == first.Finding:
			word[w.Person] = w.Answer
		}
	}
	var all, alone tally
	for _, answer := range word {
		all.add(answer)
	}
	for _, first := range blind {
		alone.add(first.Answer)
	}
	people := all.yes + all.no
	claim, ok := all.most()
	if !ok {
		return Label{People: people}, false
	}
	unchanged, given := alone.most()
	return Label{True: claim, Blind: given && unchanged == claim, Settled: all.yes > 0 && all.no > 0, People: people}, true
}

// tally is how many people said true and how many false. That a claim is true and cannot be exploited there, or that one cannot tell,
// is neither.
type tally struct{ yes, no int }

func (t *tally) add(answer string) {
	switch answer {
	case "true":
		t.yes++
	case "false":
		t.no++
	}
}

func (t tally) most() (claim, ok bool) { return t.yes > t.no, t.yes != t.no }

// answers are the first blind answer of each person, in the order they were given. Of a person's two, to a finding and to one merged
// into it, the first counts, with the change they made of it.
type answers []Word

func firstBlind(words []Word) answers {
	var out answers
	for _, w := range inOrder(words) {
		if _, answered := out.of(w.Person); w.Stage == Blind && !answered {
			out = append(out, w)
		}
	}
	return out
}

func (a answers) of(person uuid.UUID) (Word, bool) {
	at := slices.IndexFunc(a, func(w Word) bool { return w.Person == person })
	if at < 0 {
		return Word{}, false
	}
	return a[at], true
}

// inOrder is the words by their time, and by their ids at one time.
func inOrder(words []Word) []Word {
	return slices.SortedFunc(slices.Values(words), func(a, b Word) int {
		return cmp.Or(a.At.Compare(b.At), bytes.Compare(a.ID[:], b.ID[:]))
	})
}
