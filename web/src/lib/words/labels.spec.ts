import { describe, expect, it } from 'vitest'
import { labelWords, nothingToLabel, progressWords, verdictWords } from './labels'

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

describe('labelWords', () => {
  it('asks one question with four answers, whose values are the platform\'s', () => {
    expect(labelWords.question).toBe('Is the claim true?')
    expect(labelWords.answers.map(answer => answer.value)).toEqual(['true', 'false', 'not-exploitable', 'unsure'])
    expect(labelWords.open(128)).toBe('Open finding #128')
  })
})
