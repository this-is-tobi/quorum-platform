import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { decisionWords, judgementValueWords, judgementWords } from './judgement'

type State = components['schemas']['JudgementState']
type Decision = components['schemas']['Decision']

describe('judgementWords', () => {
  it.each<[State, string, string]>([
    [{ value: 'undecided' }, 'open', 'undecided'],
    [{ value: 'true' }, 'open', 'true'],
    [{ value: 'false', reason: 'wrong-claim' }, 'open', 'false: wrong claim'],
    [{ value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2'] }, 'open', 'false: checked elsewhere (1 location)'],
    [{ value: 'false', reason: 'checked-elsewhere', locations: ['src/a.ts:1-2', 'src/b.ts:3-4'] }, 'open', 'false: checked elsewhere (2 locations)'],
    [{ value: 'not-exploitable', reason: 'not-in-execute-path' }, 'open', 'not exploitable: not in the execute path'],
    [{ value: 'not-exploitable', reason: 'not-controllable' }, 'open', 'not exploitable: not controllable'],
    [{ value: 'not-exploitable', reason: 'mitigated' }, 'open', 'not exploitable: mitigated'],
    [{ value: 'undecided', expired: { on: '2026-12-01T10:00:00Z' } }, 'open', 'undecided: not exploitable expired on 2026-12-01'],
    [{ value: 'undecided' }, 'resolved', 'undecided, resolved'],
    [{ value: 'true' }, 'resolved', 'true, resolved'],
    [{ value: 'not-exploitable', reason: 'mitigated' }, 'resolved', 'not exploitable: mitigated, resolved'],
  ])('words %j with the lifecycle %s', (state, lifecycle, words) => {
    expect(judgementWords(state, lifecycle)).toBe(words)
  })

  it('words a value or a reason a later version adds by its own word, never an error', () => {
    expect(judgementValueWords({ value: 'suppressed' as never })).toBe('suppressed')
    expect(judgementValueWords({ value: 'false', reason: 'a-later-reason' })).toBe('false: a-later-reason')
    expect(judgementValueWords({ value: 'not-exploitable' })).toBe('not exploitable')
    expect(judgementValueWords({ value: 'not-exploitable', reason: 'constructor' })).toBe('not exploitable: constructor')
  })
})

describe('decisionWords', () => {
  const base: Decision = { id: 'a', axis: 'judgement', value: 'true', createdAt: '2026-12-01T10:00:00Z', decider: { name: 'Ada' } }

  it.each<[Partial<Decision>, string]>([
    [{ value: 'true' }, 'true'],
    [{ value: 'false', reason: 'checked-elsewhere', locations: ['a:1-2'] }, 'false: checked elsewhere (1 location)'],
    [{ axis: 'lifecycle', value: 'resolved' }, 'resolved'],
    [{ axis: 'lifecycle', value: 'open' }, 'reopened'],
  ])('words the decision %j', (given, words) => {
    expect(decisionWords({ ...base, ...given })).toBe(words)
  })
})
