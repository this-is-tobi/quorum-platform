import { describe, expect, it } from 'vitest'
import { axis, bandCentre, drawsRunSeats, drawsSeats, durationAxis, logDurationAxis, percent, shownLabels, shownNotes, yOf } from './scale'

describe('axis', () => {
  it('gives an empty chart the smallest axis', () => {
    expect(axis(0)).toEqual({ max: 1, ticks: [0, 1] })
  })

  it('rounds the maximum up to a nice number and ticks it', () => {
    expect(axis(24)).toEqual({ max: 25, ticks: [0, 5, 10, 15, 20, 25] })
    expect(axis(7)).toEqual({ max: 8, ticks: [0, 2, 4, 6, 8] })
  })

  it('ticks a small maximum on whole counts, never on a fraction of a finding', () => {
    expect(axis(1)).toEqual({ max: 1, ticks: [0, 1] })
    expect(axis(2)).toEqual({ max: 2, ticks: [0, 1, 2] })
    expect(axis(3)).toEqual({ max: 3, ticks: [0, 1, 2, 3] })
    expect(axis(4)).toEqual({ max: 4, ticks: [0, 1, 2, 3, 4] })
  })

  it('takes the number of ticks it is asked for as a hint', () => {
    expect(axis(100, 2).ticks).toEqual([0, 50, 100])
  })
})

describe('drawsSeats', () => {
  it('draws a seat a finding while none of the counts drawn side by side passes 14, and every one as a bar once one did', () => {
    expect(drawsSeats([14, 3, 0])).toBe(true)
    expect(drawsSeats([14, 15])).toBe(false)
    expect(drawsSeats([])).toBe(true)
  })
})

describe('drawsRunSeats', () => {
  it('draws the runs\' columns a seat a finding while none kept more than 14, and all of them as bars once one did', () => {
    expect(drawsRunSeats([{ found: 14, seen: 0 }, { found: 3, seen: 11 }])).toBe(true)
    expect(drawsRunSeats([{ found: 1, seen: 0 }, { found: 8, seen: 7 }])).toBe(false)
    expect(drawsRunSeats([])).toBe(true)
  })
})

describe('durationAxis', () => {
  it('is in minutes under two hours', () => {
    const { max, ticks, unit } = durationAxis(90 * 60_000)

    expect(unit).toBe('m')
    expect(max % 60_000).toBe(0)
    expect(max).toBeGreaterThanOrEqual(90 * 60_000)
    expect(ticks[0]).toBe(0)
    expect(ticks.at(-1)).toBe(max)
    expect(ticks.every(tick => tick % 60_000 === 0)).toBe(true)
  })

  it('is in hours from two hours', () => {
    const { max, ticks, unit } = durationAxis(30 * 3_600_000)

    expect(unit).toBe('h')
    expect(max).toBe(30 * 3_600_000)
    expect(ticks).toEqual([0, 10, 20, 30].map(hours => hours * 3_600_000))
  })

  it('is in days from 72 hours', () => {
    const { max, ticks, unit } = durationAxis(10 * 86_400_000)

    expect(unit).toBe('d')
    expect(max).toBe(10 * 86_400_000)
    expect(ticks).toEqual([0, 2, 4, 6, 8, 10].map(days => days * 86_400_000))
  })

  it('changes unit at the edges: 2 h is hours, 72 h is days', () => {
    expect(durationAxis(2 * 3_600_000 - 1).unit).toBe('m')
    expect(durationAxis(2 * 3_600_000).unit).toBe('h')
    expect(durationAxis(72 * 3_600_000 - 1).unit).toBe('h')
    expect(durationAxis(72 * 3_600_000).unit).toBe('d')
  })

  it('keeps every maximum a whole number of its unit, and an empty axis a minute', () => {
    for (const ms of [1, 59_000, 3 * 60_000 + 1, 2.5 * 3_600_000, 71 * 3_600_000, 100 * 86_400_000]) {
      const { max, unit } = durationAxis(ms)
      const size = { m: 60_000, h: 3_600_000, d: 86_400_000 }[unit]

      expect(max % size, `${ms} ms`).toBe(0)
      expect(max, `${ms} ms`).toBeGreaterThanOrEqual(ms)
    }
    expect(durationAxis(0)).toEqual({ max: 60_000, ticks: [0, 60_000], unit: 'm' })
  })
})

describe('yOf', () => {
  it('places a value between the bottom (zero) and the top (the maximum)', () => {
    expect(yOf(5, 10, 8, 168)).toBe(88)
    expect(yOf(0, 10, 8, 168)).toBe(168)
    expect(yOf(10, 10, 8, 168)).toBe(8)
  })

  it('keeps an axis of no extent at the bottom', () => {
    expect(yOf(3, 0, 8, 168)).toBe(168)
  })
})

describe('bandCentre', () => {
  it('is the middle of the i-th of n bands, as a percentage of the width', () => {
    expect(bandCentre(0, 4)).toBe(12.5)
    expect(bandCentre(3, 4)).toBe(87.5)
    expect(bandCentre(0, 1)).toBe(50)
  })
})

describe('percent', () => {
  it.each([
    [0, '0%'],
    [1, '100%'],
    [0.5, '50%'],
    [0.4677, '46.77%'],
    [7 / 13, '53.846%'],
  ])('writes the share %d as %s', (share, text) => {
    expect(percent(share)).toBe(text)
  })
})

describe('shownLabels', () => {
  const weeks = Array.from({ length: 12 }, (_, index) => `Sep ${index + 10}`)
  const drawn = (labels: string[], width: number) => shownLabels(labels, width).flatMap((shown, index) => shown ? [index] : [])

  it('draws every label that has room, and every label of a plot not yet measured', () => {
    expect(drawn(weeks, 1200)).toEqual(weeks.map((_, index) => index))
    expect(drawn(weeks, 0)).toEqual(weeks.map((_, index) => index))
  })

  it('draws every second label when a label and its gap fit in two bands, so that no two touch', () => {
    // A label of 6 characters takes 54 px; a band of 50 px holds a label every second band.
    expect(drawn(weeks, 600)).toEqual([0, 2, 4, 6, 8, 11])
  })

  it('draws fewer as the plot narrows, from the widest label and not a breakpoint', () => {
    expect(drawn(weeks, 300)).toEqual([0, 3, 6, 11])
    expect(drawn(weeks.map(week => `${week} 2026`), 400)).toEqual([0, 3, 6, 11])
  })

  it('keeps the last label by giving way the one before it, when they could not both be drawn', () => {
    const labels = ['Sep 10', 'Sep 11', 'Sep 12', 'Sep 13', 'Sep 14']

    expect(drawn(labels, 100)).toEqual([0, 4])
  })

  it('keeps the first label alone when the last cannot fit beside it', () => {
    expect(drawn(['Sep 10', 'Sep 11'], 40)).toEqual([0])
    expect(drawn(['Sep 10'], 10)).toEqual([0])
  })

  it('draws nothing for no labels', () => {
    expect(shownLabels([], 100)).toEqual([])
  })

  it('takes a label twice the room when the reader\'s text is twice the size', () => {
    expect(shownLabels(weeks, 1200, 2).flatMap((shown, index) => shown ? [index] : [])).toEqual([0, 2, 4, 6, 8, 11])
  })
})

describe('shownNotes', () => {
  const drawn = (notes: (string | undefined)[], width: number) => shownNotes(notes, width).flatMap((shown, index) => shown ? [index] : [])

  it('draws every note there is while the plot is not measured, and none for a column with no note', () => {
    expect(drawn(['public', undefined, 'public'], 0)).toEqual([0, 2])
  })

  it('draws the notes that keep a gap from the one before, and drops those that would touch it', () => {
    // A note of 6 characters is 42 px wide and wants a gap of 12: bands of 30 px keep every second note, bands of 60 px every one.
    const notes = Array.from<string>({ length: 10 }).fill('public')

    expect(drawn(notes, 300)).toEqual([0, 2, 4, 6, 8])
    expect(drawn(notes, 600)).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 8, 9])
  })

  it('takes a note, its gap and the card\'s room beside it twice as large when the reader\'s text is twice the size', () => {
    const notes = Array.from<string>({ length: 10 }).fill('public')

    expect(shownNotes(notes, 600, 2).flatMap((shown, index) => shown ? [index] : [])).toEqual([0, 2, 4, 6, 8])
  })

  it('keeps notes that stand apart whatever the width', () => {
    expect(drawn(['public', undefined, undefined, undefined, 'public'], 260)).toEqual([0, 4])
  })

  it('drops a note that would hang further over the plot\'s edge than the card leaves room for', () => {
    // `withheld` is 56 px wide: centred 25 px in, it hangs 3 px over the left edge and fits; centred 6.5 px in, it hangs 21.5 px and does not.
    expect(drawn(['withheld', undefined], 100)).toEqual([0])
    expect(drawn(['withheld', ...Array.from<undefined>({ length: 19 }).fill(undefined)], 260)).toEqual([])
  })

  it('places a duration on a log axis from 1 hour to the largest given, and at least 3 weeks', () => {
    const hour = 3_600_000
    const week = 7 * 24 * hour
    const short = logDurationAxis(2 * hour)

    expect(short.lines).toEqual([{ ms: hour, label: '1 hour' }, { ms: 24 * hour, label: '1 day' }, { ms: week, label: '1 week' }])
    // The axis reaches 3 weeks whatever the largest: 1 hour at the foot, 3 weeks at the head.
    expect(short.y(hour, 10, 110)).toBe(110)
    expect(short.y(3 * week, 10, 110)).toBeCloseTo(10)
    // Equal ratios are equal heights: from 1 hour to 1 day is as tall as from 1 day to 24 days.
    expect(short.y(hour, 10, 110) - short.y(24 * hour, 10, 110)).toBeCloseTo(short.y(24 * hour, 10, 110) - short.y(24 * 24 * hour, 10, 110))

    const long = logDurationAxis(6 * week)
    expect(long.y(6 * week, 10, 110)).toBeCloseTo(10)
  })

  it('draws a time under an hour at the foot of the log axis, never below it', () => {
    const axis = logDurationAxis(0)

    expect(axis.y(0, 10, 110)).toBe(110)
    expect(axis.y(60_000, 10, 110)).toBe(110)
  })
})
