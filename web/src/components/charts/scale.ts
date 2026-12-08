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

// A label is written in 12px tabular figures: a character takes at most this much, which errs towards fewer labels
// where it errs, so that two are never drawn into one another.
const characterWidth = 7
/** The air kept between two labels drawn side by side. */
const labelGap = 12

/**
 * Which of the labels of an axis are drawn so that none touches its neighbour, from the width the plot has. Each
 * label takes the widest label's estimated width and a gap, so the step is the least number of bands that holds one;
 * every step-th label from the first is drawn, and the last one too when it fits beyond the one before it (that one
 * gives way to it), so that the axis ends where the data does. An unmeasured plot (a width of 0) draws them all.
 */
export function shownLabels(labels: readonly string[], plotWidth: number): boolean[] {
  const shown = labels.map(() => true)
  if (plotWidth <= 0 || labels.length < 2) {
    return shown
  }
  const room = Math.max(...labels.map(label => label.length)) * characterWidth + labelGap
  const step = Math.ceil(room / (plotWidth / labels.length))
  if (step <= 1) {
    return shown
  }
  const last = labels.length - 1
  const thinned = labels.map((_, index) => index % step === 0)
  const before = Math.floor(last / step) * step
  if (before > 0 && before !== last) {
    thinned[before] = false
    thinned[last] = true
  }
  return thinned
}

// A note under a column hangs over the plot's edge by what the card's padding leaves beside it, never past it.
const edgeRoom = 16

/**
 * Which of the notes under the columns of a chart are drawn, centred on their bands: from the left, a note is drawn
 * when it keeps a gap from the last one drawn and stays within the plot and the room the card leaves at each end. A
 * column with no note has none, and an unmeasured plot (a width of 0) draws every note there is.
 */
export function shownNotes(notes: readonly (string | undefined)[], plotWidth: number): boolean[] {
  const shown = notes.map(note => note !== undefined)
  if (plotWidth <= 0) {
    return shown
  }
  const band = plotWidth / notes.length
  let edge = -Infinity
  notes.forEach((note, index) => {
    if (note === undefined) {
      return
    }
    const half = (note.length * characterWidth) / 2
    const centre = (index + 0.5) * band
    if (centre - half < edge + labelGap || centre - half < -edgeRoom || centre + half > plotWidth + edgeRoom) {
      shown[index] = false
      return
    }
    edge = centre + half
  })
  return shown
}
