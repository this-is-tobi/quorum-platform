import type { RouteLocationRaw } from 'vue-router'

/** What a mark is drawn in: a judgement, the count's single colour or the ordinal ramp. */
export type Mark = 'undecided' | 'true' | 'not-exploitable' | 'false' | 'count' | 'ramp-1' | 'ramp-2' | 'ramp-3'

/** A tooltip's lines: the first is its title, the rest its values; text only. */
export type Tip = readonly [string, ...string[]]

/** One piece of a bar or a column: what it is drawn in, how much it holds, what a pointer reads and where a click goes. */
export interface Segment {
  mark: Mark
  value: number
  tip: Tip
  to?: RouteLocationRaw
  /** What is written inside the piece when it is wide enough; its count when none is given. */
  label?: string
}

/** One entry of a legend: a mark's swatch. */
export interface LegendEntry {
  mark: Mark
  label: string
}

/** A column of a chart's table. */
export interface TableColumn {
  key: string
  label: string
  numeric?: boolean
}

/** A cell of a chart's table: its text, and where it links. */
interface TableCell {
  text: string
  to?: RouteLocationRaw
}

/** A row of a chart's table: its cells by column key. */
export interface TableRow {
  key: string
  cells: Record<string, TableCell>
}

/** A row of the horizontal stacked bars: a group, its pieces in order, and the words after the bar. */
export interface BarRow {
  key: string
  label: string
  to?: RouteLocationRaw
  segments: Segment[]
  end: string
  endTip?: Tip
}

/** A column of the stacked columns: its pieces from the bottom up, and what is written under it. */
export interface Column {
  key: string
  label: string
  /** `gap` draws the alert icon under the column: the run it stands for read its files in part. */
  flag?: 'gap'
  /** A word under the label, `public` or `withheld`. */
  note?: string
  /** A word written up the plot where the column would stand when it has nothing to draw: `withheld`. */
  absent?: string
  to?: RouteLocationRaw
  segments: Segment[]
}

/** A week of the line chart: its median and 90th percentile in ms when it has any, and whether too few were judged to trust them. */
export interface LinePoint {
  key: string
  label: string
  median?: number
  p90?: number
  hollow: boolean
  tip: Tip
}

/** A run's column: the findings it kept, the new ones apart, where it opens, what a pointer over it reads, and what is noted under it. */
export interface RunColumn {
  key: string
  label: string
  to: RouteLocationRaw
  found: number
  seen: number
  tip: Tip
  gap: boolean
  note?: string
}

/** A row of the dots with intervals: the findings judged, those that held, the interval around their share, the words beside it and what a pointer over it reads. */
export interface DotRow {
  key: string
  label: string
  judged: number
  held: number
  interval?: { low: number, high: number }
  text: string
  /** What a pointer over the row reads. */
  tip?: Tip
}
