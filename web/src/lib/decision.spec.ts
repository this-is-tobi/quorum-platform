import type { components } from '~/types/api'
import { describe, expect, it } from 'vitest'
import { batchInput, decisionInput, draftOf, headDecision, headOf, itemKey, locationsOf, maxBatch, offersOver, refusedForGood, replacedBy, rowAfter, rowWith, shownOf, undoBatches, withoutOffer } from './decision'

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

describe('decisionInput, of a suppression', () => {
  const withSuppression = { ...shown, suppressionDecision: 'suppression-id' }

  it('follows the decision of the suppression axis and carries the re-check, the note and what an admin chose', () => {
    expect(decisionInput({ axis: 'suppression', value: 'suppressed', recheck: 'row', note: ' A fixture. ' }, withSuppression, 1_000)).toEqual({
      axis: 'suppression',
      value: 'suppressed',
      recheck: 'row',
      note: 'A fixture.',
      follows: 'suppression-id',
      run: 4,
      elapsedMs: 0,
    })
    expect(decisionInput({ axis: 'suppression', value: 'suppressed', recheck: 'file', never: true }, withSuppression, 2_000)).toMatchObject({ recheck: 'file', never: true, follows: 'suppression-id', elapsedMs: 1_000 })
  })

  it('sends neither a re-check for the date alone nor a never that was not chosen', () => {
    const input = decisionInput({ axis: 'suppression', value: 'suppressed' }, { run: 4, since: 1_000 }, 1_000)

    expect(input).toEqual({ axis: 'suppression', value: 'suppressed', run: 4, elapsedMs: 0 })
    expect('recheck' in input).toBe(false)
    expect('never' in input).toBe(false)
    expect('never' in decisionInput({ axis: 'suppression', value: 'suppressed', never: false }, shown, 1_000)).toBe(false)
  })

  it('follows none for a finding nobody suppressed, and the judgement\'s and the lifecycle\'s are not its', () => {
    expect('follows' in decisionInput({ axis: 'suppression', value: 'none' }, shown, 1_000)).toBe(false)
  })
})

describe('decisionInput without a time', () => {
  it('sends no time for a decision the person did not take on a page they were reading', () => {
    const input = decisionInput({ axis: 'judgement', value: 'true' }, { run: 4 }, 9_000)

    expect(input).toEqual({ axis: 'judgement', value: 'true', run: 4 })
    expect('elapsedMs' in input).toBe(false)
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
  { id: 'newer', axis: 'judgement', value: 'true', createdAt: '2026-12-05T11:00:00Z', decider: { name: 'Tess' }, deciderType: 'person', supersedes: 'older' },
  { id: 'older', axis: 'judgement', value: 'false', reason: 'wrong-claim', createdAt: '2026-12-04T11:00:00Z', decider: { name: 'Ada' }, deciderType: 'person', supersededBy: 'newer' },
  { id: 'opened', axis: 'lifecycle', value: 'resolved', createdAt: '2026-12-03T11:00:00Z', decider: { name: 'Ada' }, deciderType: 'person' },
] satisfies components['schemas']['Decision'][]

const held = { judgement: { value: 'true' }, lifecycle: 'resolved', decisions, occurrence: { run: { number: 6 } } } satisfies Parameters<typeof shownOf>[0]

describe('headOf', () => {
  it('finds the decision of an axis that no other follows, none when the axis has none', () => {
    expect(headOf(decisions, 'judgement')).toBe('newer')
    expect(headOf(decisions, 'lifecycle')).toBe('opened')
    expect(headOf(decisions.filter(decision => decision.axis === 'judgement'), 'lifecycle')).toBeUndefined()
  })

  it('gives the decision whole, for its expiry and its reason', () => {
    expect(headDecision(decisions, 'judgement')).toBe(decisions[0])
    expect(headDecision([], 'judgement')).toBeUndefined()
  })
})

describe('shownOf', () => {
  it('is what a person was shown of a finding\'s page: its run, the decision of each axis and since when', () => {
    expect(shownOf(held, 9_000)).toEqual({ run: 6, judgementDecision: 'newer', lifecycleDecision: 'opened', since: 9_000 })
    expect(shownOf({ ...held, decisions: [...held.decisions, { ...held.decisions[0]!, id: 'held-back', axis: 'suppression', value: 'suppressed' }] }, 9_000).suppressionDecision).toBe('held-back')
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

describe('draftOf', () => {
  it('is the decision an action records at once, and none for the two that ask a reason first', () => {
    expect(draftOf('true')).toEqual({ axis: 'judgement', value: 'true' })
    expect(draftOf('undecided')).toEqual({ axis: 'judgement', value: 'undecided' })
    expect(draftOf('resolve')).toEqual({ axis: 'lifecycle', value: 'resolved' })
    expect(draftOf('reopen')).toEqual({ axis: 'lifecycle', value: 'open' })
    expect(draftOf('false')).toBeUndefined()
    expect(draftOf('not-exploitable')).toBeUndefined()
  })

  it('lifts a suppression at once, and asks the dialog for the rest of a suppression', () => {
    expect(draftOf('lift')).toEqual({ axis: 'suppression', value: 'none' })
    expect(draftOf('suppress')).toBeUndefined()
  })
})

describe('a batch', () => {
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

  it('is refused a suppression, which the platform\'s batch does not decide either', () => {
    expect(() => batchInput([row], { axis: 'suppression', value: 'suppressed' }, 'acme')).toThrow('a batch decides the judgement and the lifecycle, never a suppression')
  })

  it('takes back no suppression, which a batch does not record', () => {
    const outcome = { outcome: 'recorded' as const, project: 'acme', finding: 3, decision: { id: 's', axis: 'suppression' as const, value: 'suppressed', createdAt: '2026-12-05T11:00:00Z', decider: { name: 'Tess' }, deciderType: 'person' as const } }

    expect(undoBatches({ batch: 'b', recorded: 1, outcomes: [outcome] }, new Map())).toEqual([])
  })
})

describe('itemKey', () => {
  it('names a finding by its project and number', () => {
    expect(itemKey('acme', 12)).toBe('acme/12')
  })
})

describe('the queue\'s rows after a decision', () => {
  const row = (number: number, extra: Partial<Row> = {}): Row => ({
    number,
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
    ...extra,
  })

  describe('batchInput', () => {
    it('posts each row with the decision it follows on the axis and the run it showed', () => {
      const rows = [row(1, { judgementDecision: 'j1', lifecycleDecision: 'l1', run: 6 }), row(2)]

      expect(batchInput(rows, { axis: 'judgement', value: 'true' }, 'acme')).toEqual({
        axis: 'judgement',
        value: 'true',
        items: [{ project: 'acme', finding: 1, follows: 'j1', run: 6 }, { project: 'acme', finding: 2, run: 4 }],
      })
      expect(batchInput(rows, { axis: 'lifecycle', value: 'resolved' }, 'acme').items?.[0]).toEqual({ project: 'acme', finding: 1, follows: 'l1', run: 6 })
    })

    it('takes the project of each row across projects, and carries a reason, the places and a note that is not empty', () => {
      const rows = [row(1, { project: { slug: 'acme', name: 'Acme' } }), row(1, { project: { slug: 'beta', name: 'Beta' } })]

      expect(batchInput(rows, { axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/g.ts:1-2'], note: ' Guarded. ' })).toEqual({
        axis: 'judgement',
        value: 'false',
        reason: 'checked-elsewhere',
        locations: ['src/g.ts:1-2'],
        note: 'Guarded.',
        items: [{ project: 'acme', finding: 1, run: 4 }, { project: 'beta', finding: 1, run: 4 }],
      })
      expect('note' in batchInput(rows, { axis: 'judgement', value: 'false', reason: 'wrong-claim', note: '  ' })).toBe(false)
    })

    it('refuses a row of no project when none is given', () => {
      expect(() => batchInput([row(1)], { axis: 'judgement', value: 'true' })).toThrow('no project')
    })
  })

  describe('rowWith', () => {
    const decision = (extra: object) => ({ id: 'new', axis: 'judgement', value: 'true', createdAt: '2026-12-05T10:00:00Z', decider: { name: 'Tess' }, ...extra }) as components['schemas']['Decision']

    it('holds a judgement decision as the judgement, and the decision the next one follows', () => {
      expect(rowWith(row(1, { judgementDecision: 'old' }), decision({ value: 'false', reason: 'checked-elsewhere', locations: ['src/g.ts:1-2'] }))).toEqual(
        row(1, { judgement: { value: 'false', reason: 'checked-elsewhere', locations: ['src/g.ts:1-2'] }, judgementDecision: 'new' }),
      )
    })

    it('holds a lifecycle decision as the lifecycle', () => {
      expect(rowWith(row(1), decision({ axis: 'lifecycle', value: 'resolved' }))).toEqual(row(1, { lifecycle: 'resolved', lifecycleDecision: 'new' }))
    })
  })

  describe('replacedBy', () => {
    it('is what the row held on the axis, none for an axis nobody decided', () => {
      const held = row(1, { judgement: { value: 'false', reason: 'wrong-claim' }, judgementDecision: 'j', lifecycle: 'resolved' })

      expect(replacedBy(held, 'judgement')).toEqual({ value: 'false', reason: 'wrong-claim' })
      expect(replacedBy(held, 'lifecycle')).toBeUndefined()
      expect(replacedBy(row(1, { lifecycle: 'resolved', lifecycleDecision: 'l' }), 'lifecycle')).toEqual({ value: 'resolved' })
      expect(replacedBy(row(1), 'judgement')).toBeUndefined()
    })

    it('reads a finding\'s card as it does a row: the same four fields, a decision where the row has its id', () => {
      const card: Parameters<typeof replacedBy>[0] = { judgement: { value: 'not-exploitable', reason: 'mitigated', locations: ['src/a.ts:1'] }, lifecycle: 'resolved', judgementDecision: { id: 'j' }, lifecycleDecision: { id: 'l' } }

      expect(replacedBy(card, 'judgement')).toEqual({ value: 'not-exploitable', reason: 'mitigated', locations: ['src/a.ts:1'] })
      expect(replacedBy(card, 'lifecycle')).toEqual({ value: 'resolved' })
      expect(replacedBy({ judgement: { value: 'undecided' }, lifecycle: 'open' }, 'judgement')).toBeUndefined()
    })
  })

  describe('undoBatches', () => {
    const recorded = (finding: number, axis = 'judgement', project = 'acme') => ({ outcome: 'recorded' as const, project, finding, decision: { id: `new-${finding}`, axis, value: 'true', createdAt: '2026-12-05T10:00:00Z', decider: { name: 'Tess' } } as components['schemas']['Decision'] })
    const result = (outcomes: components['schemas']['BatchOutcome'][]) => ({ batch: 'b', recorded: outcomes.length, outcomes })

    it('makes one batch a group of findings that held the same, each following the decision just made', () => {
      const replaced = new Map<string, { value: string, reason?: string, locations?: string[] } | undefined>([
        ['acme/1', undefined],
        ['acme/2', undefined],
        ['acme/3', { value: 'false', reason: 'wrong-claim' }],
        ['acme/4', { value: 'false', reason: 'checked-elsewhere', locations: ['src/g.ts:1-2'] }],
        ['acme/5', { value: 'false', reason: 'checked-elsewhere', locations: ['src/h.ts:3-4'] }],
      ])

      expect(undoBatches(result([recorded(1), recorded(2), recorded(3), recorded(4), recorded(5)]), replaced)).toEqual([
        { axis: 'judgement', value: 'undecided', items: [{ project: 'acme', finding: 1, follows: 'new-1' }, { project: 'acme', finding: 2, follows: 'new-2' }] },
        { axis: 'judgement', value: 'false', reason: 'wrong-claim', items: [{ project: 'acme', finding: 3, follows: 'new-3' }] },
        { axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/g.ts:1-2'], items: [{ project: 'acme', finding: 4, follows: 'new-4' }] },
        { axis: 'judgement', value: 'false', reason: 'checked-elsewhere', locations: ['src/h.ts:3-4'], items: [{ project: 'acme', finding: 5, follows: 'new-5' }] },
      ])
    })

    it('skips what was not recorded, and takes open for a lifecycle nobody decided', () => {
      const skipped = { outcome: 'conflict' as const, project: 'acme', finding: 9 }

      expect(undoBatches(result([skipped, recorded(1, 'lifecycle')]), new Map())).toEqual([
        { axis: 'lifecycle', value: 'open', items: [{ project: 'acme', finding: 1, follows: 'new-1' }] },
      ])
      expect(undoBatches(result([skipped]), new Map())).toEqual([])
    })

    it('keeps the projects of a batch across projects apart by finding', () => {
      expect(undoBatches(result([recorded(1, 'judgement', 'acme'), recorded(1, 'judgement', 'beta')]), new Map([['beta/1', { value: 'true' }]]))).toEqual([
        { axis: 'judgement', value: 'undecided', items: [{ project: 'acme', finding: 1, follows: 'new-1' }] },
        { axis: 'judgement', value: 'true', items: [{ project: 'beta', finding: 1, follows: 'new-1' }] },
      ])
    })
  })
})

describe('maxBatch', () => {
  it('is what the platform decides at once', () => {
    expect(maxBatch).toBe(100)
  })
})

describe('a notice of a decision made first', () => {
  const theirs = { theirs: { id: 'theirs', axis: 'judgement' as const, value: 'true' as const, createdAt: '2026-12-05T10:00:00Z', decider: { name: 'Ada' }, deciderType: 'person' as const }, pressed: false }

  it('offers to record over theirs once theirs is named, and not before', () => {
    expect(offersOver(theirs)).toBe(true)
    expect(offersOver({ pressed: true })).toBe(false)
    expect(offersOver(undefined)).toBe(false)
    expect(offersOver(null)).toBe(false)
  })

  it('still says theirs, and offers nothing, once no press gets past the refusal', () => {
    expect(withoutOffer(theirs, true)).toEqual({ ...theirs, pressed: true, barred: true })
    expect(offersOver(withoutOffer(theirs, true))).toBe(false)
    expect(withoutOffer(undefined, true)).toBeUndefined()
  })

  it('answers a press of its own button only when that was the one pressed, whatever it answered before', () => {
    expect(withoutOffer({ ...theirs, pressed: true }, false)).toEqual({ ...theirs, pressed: false, barred: true })
  })

  it.each([
    ['authz.denied', true],
    ['project.archived', true],
    ['project.not-found', true],
    ['finding.not-found', true],
    ['finding.merged', true],
    ['decision.invalid', false],
    ['decision.never-needs-admin', false],
    ['internal', false],
    [undefined, false],
  ])('takes %s for a refusal that no press gets past: %s', (code, forGood) => {
    expect(refusedForGood(code)).toBe(forGood)
  })
})
