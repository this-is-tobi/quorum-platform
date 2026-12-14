import type { components } from '~/types/api'
import { noValue, suppressedPart } from './dashboard'
import { asOf, count } from './values'

// A count with its noun, grouped in threes as every count a person reads is (RD32).
const counted = (n: number, noun: string) => `${count(n)} ${noun}${n === 1 ? '' : 's'}`

type LastRun = Pick<components['schemas']['ProjectLastRun'], 'gaps' | 'number' | 'status'>

// The median and the stale tile say the same words on a project's dashboard and on the overview: one source.
export { medianLine, noValue, staleLine } from './dashboard'
export { addProject } from './projects'
export { allProjects, awaitingFirstRun } from './shell'

/** The page's title. */
export const overviewTitle = 'Overview'

/** What the page names when the summary it reads did not load. */
export const overviewWhat = 'the summary of every project'

/** What the page names when the proposals' measure it reads did not load. */
export const proposalsWhat = 'the proposals measure'

/** The head's line: how many projects the figures are of, and when they were read: `4 projects · as of 14:02`, and the count alone when the time is none. */
export function projectsAsOf(projects: number, at: string | Date): string {
  const read = asOf(at)
  return read === '' ? counted(projects, 'project') : `${counted(projects, 'project')} · ${read}`
}

/** The tiles' labels, which are also the first words of each one's name as a link. */
export const overviewTileLabels = {
  undecided: 'Undecided',
  judged: 'Judged, last 7 days',
  stale: 'No decision after 14 days',
  runs: 'Runs, last 7 days',
} as const

/** The undecided tile's line: how many findings are open in all, and how many of them are suppressed, in the dashboard's words, when any is. */
export function undecidedLine(open: number, suppressed = 0): string {
  return `of ${counted(open, 'open finding')}${suppressedPart(suppressed)}`
}

/** The undecided tile's link, drawn once the findings across projects have a page. */
export const openTheFindings = 'Open the findings'

/** The runs tile's line: the runs with a gap and the runs stored, not read; a part at zero is left out, and the line when both are. */
export function runsLine(withGap: number, storedUnread: number): string | undefined {
  const parts = [
    withGap > 0 ? `${count(withGap)} with a gap` : undefined,
    storedUnread > 0 ? `${count(storedUnread)} stored, not read` : undefined,
  ].filter(part => part !== undefined)
  return parts.length === 0 ? undefined : parts.join(' · ')
}

/** The projects card's title. */
export const projectsTitle = 'Projects'

/** The projects card's columns. */
export const projectColumns = { project: 'Project', lastRun: 'Last run', open: 'Open', undecided: 'Undecided', oldest: 'Oldest undecided' } as const

/**
 * The last run's cell: its number, its time (`time` is the words of it, which the page draws as a time) and what
 * became of it: no gap or its gaps for a run that was read, and for one that was not, that it was stored unread
 * or refused when it was read (W15).
 */
export function lastRunCell(run: LastRun, time: string): string {
  const gaps = run.gaps ?? 0
  const state = run.status === 'read'
    ? gaps === 0 ? 'no gap' : counted(gaps, 'gap')
    : run.status === 'stored-unread' ? 'stored, not read' : 'refused when read'
  return `#${run.number} · ${time} · ${state}`
}

/** The oldest undecided cell: the whole days, or a dash with none. */
export function oldestCell(days: number | undefined): string {
  return days === undefined ? noValue : counted(days, 'day')
}
