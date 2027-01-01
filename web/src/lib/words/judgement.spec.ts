import type { components } from '~/types/api'
import { afterEach, describe, expect, it } from 'vitest'
import { decidedFirstWords, decisionWords, holdsWords, judgementLabels, judgementValueWords, judgementWords, reasonGroup, whyFalse, whyNotExploitable } from './judgement'

type State = components['schemas']['JudgementState']
type Decision = components['schemas']['Decision']

describe('judgementLabels', () => {
  it('names what gives a finding each of the four judgements', () => {
    expect(judgementLabels).toEqual({ true: 'True', 'not-exploitable': 'Not exploitable', false: 'False', undecided: 'Set undecided' })
  })
})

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

  describe('an expired judgement', () => {
    const zone = process.env.TZ

    afterEach(() => {
      if (zone === undefined) {
        delete process.env.TZ
      } else {
        process.env.TZ = zone
      }
    })

    it('says the date it expired on in the browser\'s zone, which the UTC date of an instant near midnight is not', () => {
      const expired = { value: 'undecided', expired: { on: '2026-12-01T13:00:00Z' } }

      process.env.TZ = 'Pacific/Auckland'
      expect(judgementValueWords(expired)).toBe('undecided: not exploitable expired on 2026-12-02')
      process.env.TZ = 'America/New_York'
      expect(judgementValueWords({ ...expired, expired: { on: '2026-12-02T02:00:00Z' } })).toBe('undecided: not exploitable expired on 2026-12-01')
    })
  })

  it('words a value or a reason a later version adds by its own word, never an error', () => {
    expect(judgementValueWords({ value: 'suppressed' as never })).toBe('suppressed')
    expect(judgementValueWords({ value: 'false', reason: 'a-later-reason' })).toBe('false: a-later-reason')
    expect(judgementValueWords({ value: 'not-exploitable' })).toBe('not exploitable')
    expect(judgementValueWords({ value: 'not-exploitable', reason: 'constructor' })).toBe('not exploitable: constructor')
  })
})

describe('holdsWords', () => {
  it('says what holds the finding\'s judgement, in the words of its badge', () => {
    expect(holdsWords({ value: 'undecided' })).toBe('The finding is undecided.')
    expect(holdsWords({ value: 'true' })).toBe('The finding is true.')
    expect(holdsWords({ value: 'false', reason: 'wrong-claim' })).toBe('The finding is false: wrong claim.')
    expect(holdsWords({ value: 'false', reason: 'checked-elsewhere', locations: ['a.ts:1-2'] })).toBe('The finding is false: checked elsewhere (1 location).')
    expect(holdsWords({ value: 'not-exploitable', reason: 'mitigated' })).toBe('The finding is not exploitable: mitigated.')
  })

  it('says that a judgement expired, and on which day', () => {
    expect(holdsWords({ value: 'undecided', expired: { on: '2026-12-02T12:00:00Z' } })).toBe('The finding is undecided: not exploitable expired on 2026-12-02.')
  })
})

describe('decisionWords', () => {
  const base: Decision = { id: 'a', axis: 'judgement', value: 'true', createdAt: '2026-12-01T10:00:00Z', decider: { name: 'Ada' }, deciderType: 'person' }

  it.each<[Partial<Decision>, string]>([
    [{ value: 'true' }, 'true'],
    [{ value: 'false', reason: 'checked-elsewhere', locations: ['a:1-2'] }, 'false: checked elsewhere (1 location)'],
    [{ axis: 'lifecycle', value: 'resolved' }, 'resolved'],
    [{ axis: 'lifecycle', value: 'open' }, 'reopened'],
    [{ axis: 'suppression', value: 'suppressed' }, 'suppressed'],
    [{ axis: 'suppression', value: 'none' }, 'suppression lifted'],
  ])('words the decision %j', (given, words) => {
    expect(decisionWords({ ...base, ...given })).toBe(words)
  })
})

describe('the words of a decision that came first', () => {
  const theirs = (extra: Partial<Decision>): Decision => ({ id: 'theirs', axis: 'judgement', value: 'true', createdAt: '2026-12-01T10:00:00Z', decider: { name: 'Ada' }, deciderType: 'person', ...extra })

  it.each<[Partial<Decision>, string]>([
    [{}, 'Decided meanwhile: true, by Ada.'],
    [{ value: 'false', reason: 'wrong-claim' }, 'Decided meanwhile: false: wrong claim, by Ada.'],
    [{ value: 'undecided' }, 'Decided meanwhile: undecided, by Ada.'],
    [{ axis: 'suppression', value: 'suppressed' }, 'Decided meanwhile: suppressed, by Ada.'],
    [{ axis: 'suppression', value: 'none', deciderType: 'rule', decider: { name: '' } }, 'Decided meanwhile: suppression lifted, by the rule.'],
  ])('says %j in the words of the toasts, and who decided it', (given, words) => {
    expect(decidedFirstWords.theirs(theirs(given))).toBe(words)
  })

  it('says what is kept and what the button does, and what it says of a decision the platform did not name', () => {
    expect(decidedFirstWords.kept).toBe('What you wrote is kept. Record it over that decision, or cancel.')
    expect(decidedFirstWords.record).toBe('Record it over that decision')
    expect(decidedFirstWords.unnamed).toBe('This finding was decided meanwhile.')
  })
})

describe('the dialogs\' words', () => {
  it('names the group of reasons, and says what to do when none is chosen', () => {
    expect(reasonGroup).toEqual({ legend: 'Reason', choose: 'Choose a reason.' })
  })

  it('asks why a finding is false, in the design\'s words', () => {
    expect(whyFalse).toEqual({
      title: 'Why false?',
      reasons: [
        { value: 'wrong-claim', words: 'Wrong claim: the code does not do what the claim says' },
        { value: 'checked-elsewhere', words: 'Checked elsewhere: code the voters were not shown refutes it' },
      ],
      locations: { label: 'Where is that code?', help: 'One location a line: path:start-end, at most 16.', tooMany: 'At most 16 locations.' },
      note: 'Note (optional)',
      cancel: 'Cancel',
      record: 'Record false',
    })
  })

  it('asks why a finding is not exploitable, in the design\'s words', () => {
    const { expires: _expires, ...rest } = whyNotExploitable
    expect(rest).toEqual({
      title: 'Why not exploitable?',
      reasons: [
        { value: 'not-in-execute-path', words: 'Not in the execute path: the code is never run' },
        { value: 'not-controllable', words: 'Not controllable: no input an attacker controls reaches it' },
        { value: 'mitigated', words: 'Mitigated: something else in the system stops it' },
      ],
      note: 'Note (optional)',
      never: 'Never expire',
      neverExpires: 'It never expires.',
      cancel: 'Cancel',
      record: 'Record not exploitable',
    })
  })

  it('says how long a not exploitable judgement holds in the days the organization set, never a fixed number', () => {
    expect(whyNotExploitable.expires(180)).toBe('It expires after 180 days, then reads undecided again.')
    expect(whyNotExploitable.expires(30)).toBe('It expires after 30 days, then reads undecided again.')
    expect(whyNotExploitable.expires(1)).toBe('It expires after 1 day, then reads undecided again.')
  })
})
