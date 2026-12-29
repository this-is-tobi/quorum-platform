import type { JudgedCounts } from '~/lib/seats'
import { describe, expect, it } from 'vitest'
import { countsWords, countWords, emptySeatsLabel, halfCircleLabel } from './seats'

function counts(undecided: number, held = 0, notExploitable = 0, rejected = 0): JudgedCounts {
  return { undecided, true: held, 'not-exploitable': notExploitable, false: rejected }
}

describe('countWords', () => {
  it('says a count with its judgement, a long one in groups of three digits', () => {
    expect(countWords('true', 7)).toBe('7 true')
    expect(countWords('not-exploitable', 1240)).toBe('1,240 not exploitable')
  })
})

describe('countsWords', () => {
  it('says each judgement with its count, in the order of the seats', () => {
    expect(countsWords(counts(12, 7, 4, 8))).toBe('12 undecided, 7 true, 4 not exploitable, 8 false')
  })

  it('leaves a judgement of nothing out, and groups a long count', () => {
    expect(countsWords(counts(1240, 0, 0, 1))).toBe('1,240 undecided, 1 false')
    expect(countsWords(counts(0))).toBe('')
  })
})

describe('halfCircleLabel', () => {
  it('says what is open and how it is judged, and what of it is suppressed when something is', () => {
    expect(halfCircleLabel(31, counts(12, 7, 4, 8), 0, 0)).toBe('31 open findings: 12 undecided, 7 true, 4 not exploitable, 8 false')
    expect(halfCircleLabel(34, counts(12, 7, 4, 8), 3, 0)).toBe('34 open findings: 12 undecided, 7 true, 4 not exploitable, 8 false, 3 suppressed')
  })

  it('says what the panel could not review after what is suppressed, when something is', () => {
    expect(halfCircleLabel(34, counts(12, 7, 4, 8), 3, 2)).toBe('34 open findings: 12 undecided, 7 true, 4 not exploitable, 8 false, 3 suppressed, 2 unreviewed')
    expect(halfCircleLabel(31, counts(12, 7, 4, 8), 0, 1240)).toBe('31 open findings: 12 undecided, 7 true, 4 not exploitable, 8 false, 1,240 unreviewed')
  })

  it('takes the singular where one is meant', () => {
    expect(halfCircleLabel(1, counts(1), 0, 0)).toBe('1 open finding: 1 undecided')
  })

  it('groups a long count', () => {
    expect(halfCircleLabel(1240, counts(412, 186, 94, 548), 0, 0)).toBe('1,240 open findings: 412 undecided, 186 true, 94 not exploitable, 548 false')
  })

  it('says nothing is judged where every open finding is suppressed, or none is open', () => {
    expect(halfCircleLabel(3, counts(0), 3, 0)).toBe('3 open findings: 3 suppressed')
    expect(halfCircleLabel(0, counts(0), 0, 0)).toBe('0 open findings')
  })
})

describe('emptySeatsLabel', () => {
  it('says in words that nobody is seated', () => {
    expect(emptySeatsLabel).toBe('No finding yet: every seat is empty')
  })
})
