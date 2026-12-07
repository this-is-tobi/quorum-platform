import { describe, expect, it } from 'vitest'
import { axis, bandCentre, durationAxis, percent, yOf } from './scale'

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
