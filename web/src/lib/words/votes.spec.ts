import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { keptWords, votesWords } from './votes'

type Votes = components['schemas']['Votes']

const votes = (extra: Partial<Votes> = {}): Votes => ({ kept: 3, total: 3, dissent: [], failed: [], ...extra })

describe('votesWords', () => {
  it.each<[Votes, string]>([
    [votes(), 'all three keep it'],
    [votes({ kept: 2, total: 2 }), 'both keep it'],
    [votes({ kept: 1, total: 1 }), 'the one vote keeps it'],
    [votes({ kept: 5, total: 5 }), 'all five keep it'],
    [votes({ kept: 12, total: 12 }), 'all 12 keep it'],
    [votes({ kept: 0, total: 0 }), 'no vote'],
    [votes({ kept: 2, dissent: ['defenses'] }), 'defenses dissents'],
    [votes({ kept: 1, dissent: ['impact', 'defenses'] }), 'impact and defenses dissent'],
    [votes({ kept: 3, total: 5, dissent: ['a', 'b'] }), 'a and b dissent'],
    [votes({ kept: 2, total: 5, dissent: ['a', 'b', 'c'] }), '3 dissent'],
    // A discarded finding's rejecting lenses are not its dissent, so the count says it.
    [votes({ kept: 1 }), '1 of 3 keeps it'],
    [votes({ kept: 0 }), '0 of 3 keep it'],
    [votes({ kept: 2, failed: [{ lens: 'impact', kind: 'http', status: 503 }] }), 'impact failed (503)'],
    [votes({ kept: 0, total: 2, failed: [{ lens: 'impact', kind: 'timeout' }, { lens: 'defenses', kind: 'http', status: 429 }] }), 'impact and defenses failed (a timeout, 429)'],
    [votes({ kept: 1, failed: [{ lens: 'impact', kind: 'http', status: 503 }, { lens: 'defenses', kind: 'http', status: 503 }] }), 'impact and defenses failed (503)'],
    [votes({ kept: 0, failed: [{ lens: 'a', kind: 'timeout' }, { lens: 'b', kind: 'no-answer' }, { lens: 'c', kind: 'timeout' }] }), '3 failed (a timeout, no answer)'],
    [votes({ kept: 1, dissent: ['impact'], failed: [{ lens: 'defenses', kind: 'no-answer' }] }), 'impact dissents, defenses failed (no answer)'],
    [votes({ kept: 1, failed: [{ lens: 'impact', kind: 'a-kind-a-later-release-adds' }] }), '1 of 3 keeps it, impact failed (an unknown error)'],
  ])('words the votes %#', (given, words) => {
    expect(votesWords(given)).toBe(words)
  })
})

describe('keptWords', () => {
  it('counts the votes that kept the finding, which the marks draw', () => {
    expect(keptWords(votes({ kept: 2 }))).toBe('2 of 3 keep it')
    expect(keptWords(votes({ kept: 1 }))).toBe('1 of 3 keeps it')
    expect(keptWords(votes())).toBe('3 of 3 keep it')
  })
})
