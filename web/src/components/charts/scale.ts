import { nice, range, ticks } from 'd3-array'

type DurationUnit = 'm' | 'h' | 'd'

const unitMs: Record<DurationUnit, number> = { m: 60_000, h: 3_600_000, d: 86_400_000 }

// A count of findings is whole: when the maximum is no more than the number of ticks asked for, each whole number is a tick,
// where d3's own choice would be a fraction (a tick at 0.5 findings).
function niceAxis(max: number, count: number): { max: number, ticks: number[] } {
  if (max <= count) {
    const top = Math.max(1, Math.ceil(max))
    return { max: top, ticks: range(0, top + 1) }
  }
  const [, top = max] = nice(0, max, count)
  return { max: top, ticks: ticks(0, top, count) }
}

/** The axis of a count: a nice maximum and its ticks (d3-array's nice and ticks); 0 gives { max: 1, ticks: [0, 1] }. */
export function axis(max: number, count = 4): { max: number, ticks: number[] } {
  return niceAxis(max, count)
}

/** The axis of a duration in ms, nice in minutes under 2 h, in hours under 72 h, in days beyond; ticks in ms. */
export function durationAxis(maxMs: number, count = 4): { max: number, ticks: number[], unit: DurationUnit } {
  const unit: DurationUnit = maxMs < 2 * unitMs.h ? 'm' : maxMs < 72 * unitMs.h ? 'h' : 'd'
  const size = unitMs[unit]
  const scaled = niceAxis(maxMs / size, count)
  return { max: scaled.max * size, ticks: scaled.ticks.map(tick => tick * size), unit }
}

/** A value's pixel position on a y axis of the given top and bottom. */
export function yOf(value: number, max: number, top: number, bottom: number): number {
  return max > 0 ? bottom - (value / max) * (bottom - top) : bottom
}

/** The centre of the i-th of n bands, as a percentage of the width. */
export function bandCentre(i: number, n: number): number {
  return ((i + 0.5) / n) * 100
}

/** A share of the width as the percentage an SVG attribute takes, to three decimals at most: `46.77%`. */
export function percent(share: number): string {
  return `${Number((share * 100).toFixed(3))}%`
}
