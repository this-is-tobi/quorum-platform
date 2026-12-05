import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { historyLine, historyWords } from './history'

type Item = components['schemas']['HistoryItem']

const item = (extra: Partial<Item>): Item => ({ run: 3, file: 'src/a.ts', state: 'no-evidence', ...extra })

describe('historyWords', () => {
  it.each<[string, Item, string]>([
    ['found, kept', item({ state: 'found', list: 'kept' }), '#3 found'],
    ['found, discarded', item({ state: 'found', list: 'discarded' }), '#3 found, discarded'],
    ['found, unreviewed', item({ state: 'found', list: 'unreviewed' }), '#3 found, unreviewed'],
    ['not seen', item({ state: 'not-seen' }), '#3 not seen (src/a.ts reviewed whole)'],
    ['withheld', item({ why: 'withheld' }), '#3 not seen, the public view withheld discarded findings, so no evidence'],
    ['unasked', item({ why: 'unasked' }), '#3 not seen, the profile asked its finder nothing, so no evidence'],
    ['a gap of the profile', item({ why: 'profile-gap', reason: 'review-deadline' }), '#3 not seen, the run had a gap (the review reached its deadline), so no evidence'],
    ['a gap of a code a later release adds', item({ why: 'profile-gap', reason: 'a-later-gap' }), '#3 not seen, the run had a gap (a-later-gap), so no evidence'],
    ['no scanner report', item({ why: 'no-report', reason: 'example-scanner' }), '#3 not seen, no example-scanner report was read, so no evidence'],
    ['excluded', item({ why: 'excluded' }), '#3 not seen, src/a.ts excluded, so no evidence'],
    ['reviewed in part', item({ why: 'partial' }), '#3 not seen, src/a.ts reviewed in part, so no evidence'],
    ['absent', item({ why: 'absent' }), '#3 not seen, src/a.ts not in this run, so no evidence'],
    ['left unreviewed', item({ why: 'unreviewed', reason: 'token-cap' }), '#3 not seen, src/a.ts left unreviewed (the review\'s token cap stopped part of the profile\'s work), so no evidence'],
    ['left unreviewed with no reason', item({ why: 'unreviewed' }), '#3 not seen, src/a.ts left unreviewed, so no evidence'],
    ['a gap on the file', item({ why: 'gap', reason: 'research-failed' }), '#3 not seen, src/a.ts had a gap (a research call, of a gating profile or an advisory one, failed after its retries, or its reply was not one JSON object holding a findings array and nothing else), so no evidence'],
    ['no why', item({}), '#3 not seen, so no evidence'],
  ])('words %s', (_name, given, words) => {
    expect(historyWords(given)).toBe(words)
  })

  it('joins the items with a dot', () => {
    expect(historyLine([item({ run: 1, state: 'found', list: 'kept' }), item({ run: 2, state: 'not-seen' }), item({ run: 3, why: 'excluded' })]))
      .toBe('#1 found · #2 not seen (src/a.ts reviewed whole) · #3 not seen, src/a.ts excluded, so no evidence')
  })
})
