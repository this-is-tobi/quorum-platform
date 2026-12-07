import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { summaryWords } from './summary'

type Summary = components['schemas']['Summary']

const now = new Date('2026-12-05T12:00:00Z')

function summary(extra: Partial<Summary> = {}): Summary {
  return {
    lastRun: { number: 8, head: 'c'.repeat(40), receivedAt: '2026-12-05T09:00:00Z', view: 'full', kept: 6, gaps: 0 },
    open: { total: 7, byProfile: [{ profile: 'security', count: 5 }, { profile: 'code-review', count: 2 }] },
    triage: { undecided: 4, true: 1, false: 1, notExploitable: 1, medianDecisionMs: 47000 },
    oldestOpen: { days: 12, profile: 'security', level: 'high' },
    trend: { keptPerRun: [3, 1, 4, 1, 5, 9, 2, 6], newThisWeek: 5, resolvedThisWeek: 2 },
    undecided: { count: 4 },
    unreviewed: { count: 0 },
    judgedLast7Days: 2,
    noDecisionAfter14Days: { count: 1, of: 3 },
    ...extra,
  }
}

describe('summaryWords', () => {
  it('words each line of a project\'s summary', () => {
    expect(summaryWords('Example project', summary(), now)).toEqual({
      head: 'Example project · last run #8 of ccccccc (3h ago, a full result)',
      lines: [
        { label: 'open', text: '7: security 5 · code-review 2' },
        { label: 'triage', text: '4 undecided · 1 true · 1 false · 1 not exploitable · median 47s to decide, last 7 days' },
        { label: 'proofs', text: 'none validated: no validator runs on this platform yet' },
        { label: 'ageing', text: 'oldest open 12 days (security, high) · no due dates set' },
        { label: 'trend', text: 'kept per run, last 8: 3 1 4 1 5 9 2 6 · new this week 5 · resolved this week 2' },
      ],
    })
  })

  it('says a public view, a run with no head, and a day in the singular', () => {
    const words = summaryWords('p', summary({
      lastRun: { number: 1, receivedAt: '2026-12-05T11:59:30Z', view: 'public', kept: 0, gaps: 0 },
      oldestOpen: { days: 1, profile: 'security' },
    }), now)

    expect(words.head).toBe('p · last run #1 (just now, a public view)')
    expect(words.lines.find(line => line.label === 'ageing')?.text).toBe('oldest open 1 day (security, unreviewed) · no due dates set')
  })

  it('says no run yet, and what is none: no open finding, no decision measured, no kept finding', () => {
    expect(summaryWords('p', summary({
      lastRun: undefined,
      open: { total: 0, byProfile: [] },
      triage: { undecided: 0, true: 0, false: 0, notExploitable: 0 },
      oldestOpen: undefined,
      trend: { keptPerRun: [], newThisWeek: 0, resolvedThisWeek: 0 },
    }), now)).toEqual({
      head: 'p · no run yet',
      lines: [
        { label: 'open', text: '0' },
        { label: 'triage', text: '0 undecided · 0 true · 0 false · 0 not exploitable' },
        { label: 'proofs', text: 'none validated: no validator runs on this platform yet' },
        { label: 'ageing', text: 'no open finding · no due dates set' },
        { label: 'trend', text: 'kept per run, last 8: none · new this week 0 · resolved this week 0' },
      ],
    })
  })
})
