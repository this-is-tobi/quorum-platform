import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { decisionInput, headOf, locationsOf, rowAfter, shownOf } from './decision'

const shown = { run: 4, judgementDecision: 'judgement-id', lifecycleDecision: 'lifecycle-id', since: 1_000 }

describe('decisionInput', () => {
  it('sends the run the person was shown, the decision of the axis it replaces and how long they took', () => {
    expect(decisionInput({ axis: 'judgement', value: 'true' }, shown, 4_200)).toEqual({
      axis: 'judgement',
      value: 'true',
      follows: 'judgement-id',
      run: 4,
      elapsedMs: 3_200,
    })
    expect(decisionInput({ axis: 'lifecycle', value: 'resolved' }, shown, 1_000)).toEqual({
      axis: 'lifecycle',
      value: 'resolved',
      follows: 'lifecycle-id',
      run: 4,
      elapsedMs: 0,
    })
  })

  it('follows nothing when the person was shown no decision on the axis, and never takes a negative time', () => {
    const input = decisionInput({ axis: 'judgement', value: 'true' }, { run: 1, since: 5_000 }, 1_000)

    expect(input).toEqual({ axis: 'judgement', value: 'true', run: 1, elapsedMs: 0 })
    expect('follows' in input).toBe(false)
  })

  it('carries a reason, the places of a checked elsewhere judgement, one a line, and a note that is not empty', () => {
    expect(decisionInput({ axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2', 'src/b.ts:3-4'], note: ' The guard stops it. ' }, shown, 1_000)).toEqual({
      axis: 'judgement',
      value: 'false',
      reason: 'checked-elsewhere',
      locations: ['src/a.ts:1-2', 'src/b.ts:3-4'],
      note: 'The guard stops it.',
      follows: 'judgement-id',
      run: 4,
      elapsedMs: 0,
    })
    expect(decisionInput({ axis: 'judgement', value: 'false', reason: 'wrong-claim', note: '   ' }, shown, 1_000)).toEqual({
      axis: 'judgement',
      value: 'false',
      reason: 'wrong-claim',
      follows: 'judgement-id',
      run: 4,
      elapsedMs: 0,
    })
  })
})

describe('locationsOf', () => {
  it('reads the places one a line, without the blank lines or the white space around each', () => {
    expect(locationsOf('src/a.ts:1-2\n  src/b.ts:3-4  \r\n\n\n')).toEqual(['src/a.ts:1-2', 'src/b.ts:3-4'])
    expect(locationsOf('')).toEqual([])
  })
})

type Row = components['schemas']['FindingRow']

const decisions = [
  { id: 'newer', axis: 'judgement', value: 'true', createdAt: '2026-12-05T11:00:00Z', decider: { name: 'Tess' }, supersedes: 'older' },
  { id: 'older', axis: 'judgement', value: 'false', reason: 'wrong-claim', createdAt: '2026-12-04T11:00:00Z', decider: { name: 'Ada' }, supersededBy: 'newer' },
  { id: 'opened', axis: 'lifecycle', value: 'resolved', createdAt: '2026-12-03T11:00:00Z', decider: { name: 'Ada' } },
] satisfies components['schemas']['Decision'][]

const held = { judgement: { value: 'true' }, lifecycle: 'resolved', decisions, occurrence: { run: { number: 6 } } } satisfies Parameters<typeof shownOf>[0]

describe('headOf', () => {
  it('finds the decision of an axis that no other follows, none when the axis has none', () => {
    expect(headOf(decisions, 'judgement')).toBe('newer')
    expect(headOf(decisions, 'lifecycle')).toBe('opened')
    expect(headOf(decisions.filter(decision => decision.axis === 'judgement'), 'lifecycle')).toBeUndefined()
  })
})

describe('shownOf', () => {
  it('is what a person was shown of a finding\'s page: its run, the decision of each axis and since when', () => {
    expect(shownOf(held, 9_000)).toEqual({ run: 6, judgementDecision: 'newer', lifecycleDecision: 'opened', since: 9_000 })
  })
})

describe('rowAfter', () => {
  const row: Row = {
    number: 3,
    profile: 'security',
    list: 'kept',
    level: 'high',
    votes: { kept: 3, total: 3, dissent: [], failed: [] },
    judgement: { value: 'undecided' },
    lifecycle: 'open',
    run: 4,
    firstSeen: '2026-12-01T10:00:00Z',
    firstRun: 2,
    runs: 3,
    file: 'src/a.ts',
    line: 5,
    summary: 'Claim.',
  }

  it('makes the row of a finding from what its page holds now, the rest of the row as it was', () => {
    expect(rowAfter(row, held)).toEqual({ ...row, judgement: { value: 'true' }, lifecycle: 'resolved', run: 6, judgementDecision: 'newer', lifecycleDecision: 'opened' })
  })

  it('leaves out the id of an axis nobody decided, so that the next decision follows none', () => {
    const after = rowAfter({ ...row, judgementDecision: 'gone', lifecycleDecision: 'gone' }, { ...held, decisions: [] })

    expect('judgementDecision' in after).toBe(false)
    expect('lifecycleDecision' in after).toBe(false)
  })
})
