import { describe, expect, it } from 'vitest'
import {
  agreementOfTwo,
  disagreementWords,
  labelledWords,
  labelWords,
  lineWords,
  meterWords,
  nothingToLabel,
  progressWords,
  targetWords,
  verdictWords,
} from './labels'

const vote = (keep: boolean, failed = false) => ({ lens: 'real', keep, ...(failed ? { failure: { kind: 'timeout' } } : {}) })

describe('progressWords', () => {
  it('says how many the person answered and how many are left', () => {
    expect(progressWords({ answered: 12, left: 31, publicViews: 0 })).toBe('You answered 12. 31 are left.')
    expect(progressWords({ answered: 0, left: 1, publicViews: 0 })).toBe('You answered 0. 1 is left.')
    expect(progressWords({ answered: 1204, left: 0, publicViews: 0 })).toBe('You answered 1,204. 0 are left.')
  })

  it('says how many a public view leaves out', () => {
    expect(progressWords({ answered: 2, left: 3, publicViews: 1 })).toBe('You answered 2. 3 are left. 1 more comes from a public view, which withholds what was discarded, so it is left out.')
    expect(progressWords({ answered: 2, left: 3, publicViews: 4 })).toBe('You answered 2. 3 are left. 4 more come from public views, which withhold what was discarded, so they are left out.')
  })
})

describe('verdictWords', () => {
  const kept = { list: 'kept' as const, level: 'high' as const, votes: [vote(true), vote(true), vote(true), vote(false)] }

  it('says what the person said, then what the panel did with how many votes', () => {
    expect(verdictWords(['false'], kept)).toBe('You said false. The panel kept it with high confidence, 3 votes of 4.')
    expect(verdictWords(['true'], { list: 'discarded', votes: [vote(true), vote(false), vote(false), vote(false)] })).toBe('You said true. The panel discarded it, 1 vote of 4.')
    expect(verdictWords(['true'], { list: 'discarded', votes: [vote(false)] })).toBe('You said true. The panel discarded it, 0 votes of 1.')
    expect(verdictWords(['not-exploitable'], { list: 'unreviewed', votes: [vote(false, true)] })).toBe('You said true and not exploitable. The panel left it unreviewed.')
  })

  it('counts a vote that failed as no vote for it', () => {
    expect(verdictWords(['true'], { list: 'discarded', votes: [vote(true), vote(true, true)] })).toBe('You said true. The panel discarded it, 1 vote of 2.')
  })

  it('says both answers of a person who changed their mind', () => {
    expect(verdictWords(['false', 'true'], kept)).toBe('You said false, then true. The panel kept it with high confidence, 3 votes of 4.')
    expect(verdictWords(['true', 'unsure'], kept)).toContain('You said true, then that you cannot tell. ')
    expect(verdictWords(['unsure'], kept)).toContain('You said that you cannot tell. ')
  })
})

describe('nothingToLabel', () => {
  it('says that everything was answered, or that nothing waits, or what public views withhold', () => {
    expect(nothingToLabel({ answered: 3, publicViews: 0 })).toEqual({ title: 'Nothing left to label', why: 'You answered or decided on every finding of a full result.' })
    expect(nothingToLabel({ answered: 0, publicViews: 0 })).toEqual({ title: 'Nothing to label', why: 'No finding of a full result waits for you: the project has none, or you decided on each.' })
    expect(nothingToLabel({ answered: 0, publicViews: 6 })).toEqual({ title: 'Nothing to label', why: '6 findings come from public views, which withhold what was discarded, so none of them can be labelled blind.' })
    expect(nothingToLabel({ answered: 2, publicViews: 1 })).toEqual({ title: 'Nothing left to label', why: '1 finding comes from a public view, which withholds what was discarded, so it cannot be labelled blind.' })
  })
})

describe('lineWords', () => {
  it('says the line the claim cites and the commit whose files the review read, in seven characters', () => {
    expect(lineWords(31, '3f2a9c1d0e8b7a6c5d4e3f2a1b0c9d8e7f6a5b4c')).toBe('Line 31 at 3f2a9c1')
  })

  it('says either alone, no line for a finding of a whole file, and nothing of neither', () => {
    expect(lineWords(31, undefined)).toBe('Line 31')
    expect(lineWords(31, '')).toBe('Line 31')
    expect(lineWords(0, '3f2a9c1d')).toBe('At 3f2a9c1')
    expect(lineWords(undefined, '3f2a9c1d')).toBe('At 3f2a9c1')
    expect(lineWords(0, undefined)).toBe('')
    expect(lineWords(undefined, '')).toBe('')
  })
})

describe('labelWords', () => {
  it('says in the panel\'s place that it stays covered, and under the buttons that the first answer is kept, neither saying a thing of the panel', () => {
    expect(labelWords.covered).toBe('What the panel said stays covered until you answer.')
    expect(labelWords.firstKept).toBe('Your first answer is kept as it is.')
  })

  it('asks one question with four answers, whose values are the platform\'s', () => {
    expect(labelWords.question).toBe('Is the claim true?')
    expect(labelWords.answers.map(answer => answer.value)).toEqual(['true', 'false', 'not-exploitable', 'unsure'])
    expect(labelWords.open(128)).toBe('Open finding #128')
  })
})

describe('the words of a project\'s labels', () => {
  const counts = { true: 41, false: 62, blind: 80, target: { from: 150, to: 170 }, pairs: { bothTrue: 0, bothFalse: 0, firstTrue: 0, secondTrue: 0, leftOut: 0 }, minPairs: 30, disagreements: 0 }
  const agreement = (pairs: Partial<typeof counts.pairs>, kappa?: number) => agreementOfTwo({ ...counts, pairs: { ...counts.pairs, ...pairs }, kappa })

  it('says how many findings are labelled each way, and how many of the labels are blind', () => {
    expect(labelledWords(counts)).toBe('41 findings labelled true, 62 false. 80 of the 103 labels are blind.')
    expect(labelledWords({ ...counts, true: 1, false: 0, blind: 1 })).toBe('1 finding labelled true, 0 false. The label is blind.')
    expect(labelledWords({ ...counts, true: 0, false: 1, blind: 0 })).toBe('0 findings labelled true, 1 false. The label is not blind.')
    expect(labelledWords({ ...counts, true: 2, false: 1, blind: 1 })).toBe('2 findings labelled true, 1 false. 1 of the 3 labels is blind.')
    expect(labelledWords({ ...counts, true: 1200, false: 1, blind: 0 })).toBe('1,200 findings labelled true, 1 false. 0 of the 1,201 labels are blind.')
    expect(labelledWords({ ...counts, true: 0, false: 0, blind: 0 })).toBe('No finding is labelled yet.')
  })

  it('says how far the labels are from what a measurement of the panel needs, and that they are enough once they are', () => {
    expect(targetWords(counts)).toBe('41 of the 150 to 170 true labels a measurement of the panel needs.')
    expect(targetWords({ ...counts, true: 149 })).toBe('149 of the 150 to 170 true labels a measurement of the panel needs.')
    expect(targetWords({ ...counts, true: 150 })).toBe('150 true labels, enough for a measurement of the panel, which needs 150 to 170.')
  })

  it('gives the counts alone under 30 pairs, since kappa on a few swings on one answer', () => {
    expect(agreement({})).toBe('No two people answered the same finding blind with true or false yet.')
    expect(agreement({ bothTrue: 1 })).toBe('1 of 1 pair agrees: 1 both true, 0 both false. Too few to correct for chance, which starts at 30 pairs.')
    expect(agreement({ bothTrue: 5, bothFalse: 4, firstTrue: 2, secondTrue: 1 })).toBe('9 of 12 pairs agree: 5 both true, 4 both false. Too few to correct for chance, which starts at 30 pairs.')
  })

  it('gives kappa from 30 pairs, and says when it says nothing', () => {
    expect(agreement({ bothTrue: 20, firstTrue: 5, secondTrue: 10, bothFalse: 15 }, 0.4)).toBe('35 of 50 pairs agree: 20 both true, 15 both false. Kappa 0.40.')
    expect(agreement({ bothTrue: 10, firstTrue: 10, secondTrue: 10 }, -0.4999)).toBe('10 of 30 pairs agree: 10 both true, 0 both false. Kappa -0.50.')
    expect(agreement({ bothTrue: 31 })).toBe('31 of 31 pairs agree, all true. Kappa says nothing when everybody gives one answer.')
    expect(agreement({ bothFalse: 30 })).toBe('30 of 30 pairs agree, all false. Kappa says nothing when everybody gives one answer.')
  })

  it('counts beside the pairs the findings two people answered that make none', () => {
    expect(agreement({ leftOut: 1 })).toBe('No two people answered the same finding blind with true or false yet. 1 finding two people answered is no pair: they did not both say true or false.')
    expect(agreement({ bothTrue: 2, leftOut: 3 })).toContain(' 3 findings two people answered are no pairs: they did not both say true or false.')
  })

  it('says how many disagreements wait, and nothing of none', () => {
    expect(disagreementWords(0)).toBe('')
    expect(disagreementWords(1)).toBe('1 disagreement waits for one more person.')
    expect(disagreementWords(3)).toBe('3 disagreements wait for one more person.')
  })

  it('says no percentage of anything, at any count of pairs', () => {
    for (const pairs of [0, 1, 12, 30, 50]) {
      expect(agreement({ bothTrue: pairs }, pairs >= 30 ? 0.62 : undefined)).not.toMatch(/%|percent/)
    }
  })

  it('names the meter by the two figures it draws', () => {
    expect(meterWords(41, 150)).toBe('41 of 150')
    expect(meterWords(1204, 1500)).toBe('1,204 of 1,500')
  })
})
