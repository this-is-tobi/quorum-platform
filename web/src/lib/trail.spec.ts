import type { AuditEntry } from './words/audit'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { trailDays } from './trail'

const entry = (seq: number, at: string) => ({ seq, at, actor: { type: 'platform' }, action: 'session.ended', object: { type: 'organization' }, detail: {}, hash: '0'.repeat(64) }) as AuditEntry
// What a day shows: its key, the line over its heading, and each entry's number with the lines over and under its ring.
const drawn = (days: ReturnType<typeof trailDays>) => days.map(day => [day.day, day.over, day.lines.map(line => [line.entry.seq, line.above, line.below])])

let zone: string | undefined
beforeEach(() => {
  zone = process.env.TZ
  process.env.TZ = 'Europe/Paris'
})
afterEach(() => {
  if (zone === undefined) {
    delete process.env.TZ
  } else {
    process.env.TZ = zone
  }
})

// Noon in Paris on 4 March, which is 11:00 UTC.
const now = new Date('2026-03-04T11:00:00Z')
// No filter, and older entries still to be read.
const every = { filtered: false, brokenAt: undefined, allRead: false }

describe('trailDays', () => {
  it('puts an entry of one second before midnight and one of one second after on their own days, in the reader\'s zone', () => {
    // 23:00:00 UTC is midnight in Paris.
    const days = trailDays([entry(3, '2026-03-03T23:00:01Z'), entry(2, '2026-03-03T22:59:59Z'), entry(1, '2026-03-03T10:00:00Z')], every, now)

    expect(days.map(day => [day.day, day.lines.map(line => line.entry.seq)])).toEqual([['2026-03-04', [3]], ['2026-03-03', [2, 1]]])
  })

  it('heads a day once, however the entries of a midnight are ordered, and keeps their order', () => {
    // Two acts of one moment may be recorded in another order than their clocks: the line over 23:59:59 says after midnight.
    const days = trailDays([entry(3, '2026-03-03T22:59:59Z'), entry(2, '2026-03-03T23:00:01Z'), entry(1, '2026-03-03T22:00:00Z')], every, now)

    expect(days.map(day => [day.day, day.lines.map(line => line.entry.seq)])).toEqual([['2026-03-03', [3, 2, 1]]])
  })

  it('takes an entry dated after now as today\'s', () => {
    const days = trailDays([entry(2, '2026-03-05T11:00:00Z'), entry(1, '2026-03-04T08:00:00Z')], every, now)

    expect(days.map(day => [day.day, day.lines.map(line => line.entry.seq)])).toEqual([['2026-03-04', [2, 1]]])
  })

  it('joins neighbours with a whole line, over the day\'s heading too, and stops under entry 1', () => {
    const days = trailDays([entry(3, '2026-03-04T08:00:00Z'), entry(2, '2026-03-04T07:00:00Z'), entry(1, '2026-03-03T10:00:00Z')], every, now)

    expect(drawn(days)).toEqual([
      ['2026-03-04', undefined, [[3, 'solid', 'solid'], [2, 'solid', 'solid']]],
      ['2026-03-03', 'solid', [[1, 'solid', undefined]]],
    ])
  })

  it('goes on under the last entry read while older ones are not read yet', () => {
    const days = trailDays([entry(53, '2026-03-04T08:00:00Z'), entry(52, '2026-03-04T07:00:00Z')], every, now)

    expect(days[0]!.lines.at(-1)!.below).toBe('solid')
  })

  it('dashes the line between two entries that are no neighbours, and draws none past the ends of a filtered log', () => {
    const days = trailDays([entry(9, '2026-03-04T08:00:00Z'), entry(8, '2026-03-04T07:00:00Z'), entry(5, '2026-03-04T06:00:00Z'), entry(2, '2026-03-03T10:00:00Z')], { filtered: true, brokenAt: undefined, allRead: false }, now)

    expect(drawn(days)).toEqual([
      ['2026-03-04', undefined, [[9, undefined, 'solid'], [8, 'solid', 'dashed'], [5, 'dashed', 'dashed']]],
      ['2026-03-03', 'dashed', [[2, 'dashed', undefined]]],
    ])
  })

  it('breaks the line on both sides of the entry where the chain breaks, and marks that entry alone', () => {
    const days = trailDays([entry(3, '2026-03-04T08:00:00Z'), entry(2, '2026-03-04T07:00:00Z'), entry(1, '2026-03-04T06:00:00Z')], { filtered: false, brokenAt: 2, allRead: false }, now)

    expect(days[0]!.lines.map(line => [line.entry.seq, line.broken, line.above, line.below])).toEqual([
      [3, false, 'solid', 'solid'],
      [2, true, 'broken', 'broken'],
      [1, false, 'solid', undefined],
    ])
  })

  it('breaks the line between two entries that are no neighbours when no filter left any out', () => {
    // Entries 7 and 6 are gone: the check says 6 is the first number no entry has.
    const days = trailDays([entry(9, '2026-03-04T08:00:00Z'), entry(8, '2026-03-04T07:00:00Z'), entry(5, '2026-03-03T10:00:00Z')], { filtered: false, brokenAt: 6, allRead: false }, now)

    expect(drawn(days)).toEqual([
      ['2026-03-04', undefined, [[9, 'solid', 'solid'], [8, 'solid', 'broken']]],
      ['2026-03-03', 'broken', [[5, 'broken', 'solid']]],
    ])
    expect(days.flatMap(day => day.lines).some(line => line.broken)).toBe(false)
  })

  it('breaks the line over the newest entry when the chain breaks past it: the newest were cut off', () => {
    const days = trailDays([entry(8, '2026-03-04T08:00:00Z'), entry(7, '2026-03-04T07:00:00Z')], { filtered: false, brokenAt: 10, allRead: false }, now)

    expect(drawn(days)).toEqual([['2026-03-04', undefined, [[8, 'broken', 'solid'], [7, 'solid', 'solid']]]])
  })

  it('keeps the dashes of a filter where it left entries out, whatever the check found', () => {
    const entries = [entry(9, '2026-03-04T08:00:00Z'), entry(5, '2026-03-03T10:00:00Z')]

    for (const brokenAt of [7, 12]) {
      expect(drawn(trailDays(entries, { filtered: true, brokenAt, allRead: true }, now))).toEqual([
        ['2026-03-04', undefined, [[9, undefined, 'dashed']]],
        ['2026-03-03', 'dashed', [[5, 'dashed', undefined]]],
      ])
    }
  })

  it('leaves the days alone for the time of the entry where the chain breaks, which may be what was altered', () => {
    const days = trailDays([entry(3, '2026-03-03T12:00:00Z'), entry(2, '2001-01-01T12:00:00Z'), entry(1, '2026-03-03T10:00:00Z')], { filtered: false, brokenAt: 2, allRead: false }, now)

    expect(days.map(day => [day.day, day.lines.map(line => line.entry.seq)])).toEqual([['2026-03-03', [3, 2, 1]]])
    expect(days[0]!.lines[1]!.entry.at).toBe('2001-01-01T12:00:00Z')
  })

  it('draws no line past an end of the trail for the entry where the chain breaks', () => {
    // Under entry 1 there is nothing, and past the ends of a filtered log nothing is drawn.
    const first = trailDays([entry(2, '2026-03-04T08:00:00Z'), entry(1, '2026-03-04T07:00:00Z')], { filtered: false, brokenAt: 1, allRead: false }, now)
    const filtered = trailDays([entry(9, '2026-03-04T08:00:00Z'), entry(5, '2026-03-04T07:00:00Z')], { filtered: true, brokenAt: 9, allRead: true }, now)
    const oldest = trailDays([entry(9, '2026-03-04T08:00:00Z'), entry(5, '2026-03-04T07:00:00Z')], { filtered: true, brokenAt: 5, allRead: true }, now)

    expect(drawn(first)[0]![2]).toEqual([[2, 'solid', 'solid'], [1, 'broken', undefined]])
    expect(drawn(filtered)[0]![2]).toEqual([[9, undefined, 'broken'], [5, 'dashed', undefined]])
    expect(drawn(oldest)[0]![2]).toEqual([[9, undefined, 'dashed'], [5, 'broken', undefined]])
  })

  it('breaks the line under the oldest entry when everything is read and it is not entry 1: the oldest were removed', () => {
    const entries = [entry(9, '2026-03-04T08:00:00Z'), entry(8, '2026-03-04T07:00:00Z')]
    const under = (given: { filtered: boolean, allRead: boolean }) => trailDays(entries, { brokenAt: 1, ...given }, now)[0]!.lines.at(-1)!.below

    expect(under({ filtered: false, allRead: true })).toBe('broken')
    // While older entries are unread the line goes on to them, and a filtered list stops at its end.
    expect(under({ filtered: false, allRead: false })).toBe('solid')
    expect(under({ filtered: true, allRead: true })).toBeUndefined()
    expect(trailDays([entry(2, '2026-03-04T08:00:00Z'), entry(1, '2026-03-04T07:00:00Z')], { filtered: false, allRead: true }, now)[0]!.lines.at(-1)!.below).toBeUndefined()
  })

  const listed = (days: ReturnType<typeof trailDays>) => days.map(day => [day.day, day.lines.map(line => line.entry.seq)])

  it.each([
    ['', false],
    [' of a filtered log', true],
  ])('heads the newest entry%s with its own day when the chain breaks at it, not with today', (_, filtered) => {
    const days = trailDays([entry(3, '2026-02-25T12:00:00Z'), entry(2, '2026-02-25T10:00:00Z')], { filtered, brokenAt: 3, allRead: false }, now)

    expect(listed(days)).toEqual([['2026-02-25', [3, 2]]])
  })

  it('takes for the newest entry, where the chain breaks, the later of its day and the next one\'s, never past today', () => {
    const top = (at: string, next: string) => listed(trailDays([entry(3, at), entry(2, next)], { filtered: false, brokenAt: 3, allRead: false }, now))

    // Altered to 2001, it moves nothing: it stands under the next entry's day.
    expect(top('2001-01-01T12:00:00Z', '2026-02-25T10:00:00Z')).toEqual([['2026-02-25', [3, 2]]])
    expect(top('2026-03-01T12:00:00Z', '2026-02-25T10:00:00Z')).toEqual([['2026-03-01', [3]], ['2026-02-25', [2]]])
    expect(top('2030-01-01T12:00:00Z', '2026-02-25T10:00:00Z')).toEqual([['2026-03-04', [3]], ['2026-02-25', [2]]])
  })

  it('heads an entry that is alone in the list, where the chain breaks, with its own day', () => {
    const days = trailDays([entry(3, '2026-02-25T12:00:00Z')], { filtered: true, brokenAt: 3, allRead: true }, now)

    expect(listed(days)).toEqual([['2026-02-25', [3]]])
  })

  it('has nothing to draw with no entry', () => {
    expect(trailDays([], every, now)).toEqual([])
  })
})
