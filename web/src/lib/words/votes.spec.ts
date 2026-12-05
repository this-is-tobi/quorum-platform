import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { votesWords } from './votes'

type Votes = components['schemas']['Votes']

const votes = (extra: Partial<Votes> = {}): Votes => ({ kept: 3, total: 3, dissent: [], failed: [], ...extra })

describe('votesWords', () => {
  it.each<[Votes, string]>([
    [votes(), '3 of 3'],
    [votes({ kept: 2, dissent: ['defenses'] }), '2 of 3, defenses dissents'],
    [votes({ kept: 1, dissent: ['impact', 'defenses'] }), '1 of 3, impact and defenses dissent'],
    [votes({ kept: 3, total: 5, dissent: ['a', 'b', 'c'] }), '3 of 5, 3 dissent'],
    [votes({ kept: 1, failed: [{ lens: 'impact', kind: 'http', status: 503 }] }), '1 of 3, 1 failed (503)'],
    [votes({ kept: 0, failed: [{ lens: 'impact', kind: 'timeout' }, { lens: 'defenses', kind: 'http', status: 429 }] }), '0 of 3, 2 failed (a timeout, 429)'],
    [votes({ kept: 1, failed: [{ lens: 'impact', kind: 'http', status: 503 }, { lens: 'defenses', kind: 'http', status: 503 }] }), '1 of 3, 2 failed (503)'],
    [votes({ kept: 1, dissent: ['impact'], failed: [{ lens: 'defenses', kind: 'no-answer' }] }), '1 of 3, impact dissents, 1 failed (no answer)'],
    [votes({ kept: 0, failed: [{ lens: 'impact', kind: 'a-kind-a-later-release-adds' }] }), '0 of 3, 1 failed (an unknown error)'],
  ])('words the votes %#', (given, words) => {
    expect(votesWords(given)).toBe(words)
  })
})
